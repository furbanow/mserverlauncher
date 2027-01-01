package app

import (
	"context"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"slices"
)

// ModPlan is a change of the mods of a server, ready to be applied. Making it
// does not change anything on the disk.
type ModPlan struct {
	// Titles of the mods, to explain the change.
	Added     []string // automatic mods which come with the one asked for
	Updated   []string
	Disabled  []string
	Reenabled []string
	Removed   []string

	server      Server
	mods        []Mod  // all the mods once applied
	jar         string // new version of the server, "" to keep it
	game        string
	backup      bool
	loader      string // "" for an official server
	launcherURL string // "" to keep the launcher already there
}

// Empty tells that applying the plan would change nothing.
func (p *ModPlan) Empty() bool {
	same := func(a, b Mod) bool { return a.VersionId == b.VersionId && a.File == b.File && a.Enabled == b.Enabled }
	return p.jar == "" && p.launcherURL == "" && slices.EqualFunc(p.server.Mods, p.mods, same)
}

// finish compares the mods with the current ones, and chooses the version of Fabric.
func (p *ModPlan) finish(ctx context.Context, updateFabric bool) (*ModPlan, error) {
	p.mods = tidyMods(p.mods)
	before := map[string]Mod{}
	key := func(m Mod) string {
		if m.Manual() {
			return "file:" + m.File
		}
		return m.Project
	}
	for _, m := range p.server.Mods {
		before[key(m)] = m
	}
	for _, m := range p.mods {
		old, found := before[key(m)]
		delete(before, key(m))
		switch {
		case !found && m.Auto:
			p.Added = append(p.Added, m.Title)
		case !found || m.Auto:
		case old.Enabled && !m.Enabled:
			p.Disabled = append(p.Disabled, m.Title)
		case !old.Enabled && m.Enabled:
			p.Reenabled = append(p.Reenabled, m.Title)
		case old.VersionId != m.VersionId:
			p.Updated = append(p.Updated, m.Title)
		}
	}
	for _, m := range p.server.Mods {
		if _, gone := before[key(m)]; gone {
			p.Removed = append(p.Removed, m.Title)
		}
	}

	// Without mods, the server becomes an official one again.
	if len(p.mods) == 0 {
		return p, nil
	}
	if p.game == "" {
		game, err := p.server.GameVersion()
		if err != nil {
			return nil, err
		}
		p.game = game
	}
	config := LoadServerConfig(path.Join(p.server.Path, serverConfigFile))
	_, err := os.Stat(path.Join(p.server.Path, fabricJar))
	installed := err == nil && config.Fabric != "" && config.FabricGame == p.game
	p.loader = config.Fabric
	if p.loader == "" && !slices.ContainsFunc(p.mods, func(m Mod) bool { return m.Enabled }) {
		return p, nil
	}
	if installed && !updateFabric {
		return p, nil
	}
	loader, launcherURL, err := findFabric(ctx, p.game)
	if err != nil {
		return nil, err
	}
	if !installed || loader != config.Fabric {
		p.loader, p.launcherURL = loader, launcherURL
	}
	return p, nil
}

// ── Making a plan ──────────────────────────────────────────────────────────

// resolver chooses the versions of mods which work together.
type resolver struct {
	ctx  context.Context
	game string
	mods map[string]Mod // by project
	// current are the mods of the server, whose files are used again when possible.
	current []Mod
	fetched map[string]*Mod
}

// split separates the jars added by hand from the mods of the catalogue.
func split(mods []Mod) (manual []Mod, byProject map[string]Mod) {
	byProject = map[string]Mod{}
	for _, m := range mods {
		if m.Manual() {
			manual = append(manual, m)
		} else {
			byProject[m.Project] = m
		}
	}
	return manual, byProject
}

func (r *resolver) fetch(id string) (Mod, error) {
	m := r.fetched[id]
	if m == nil {
		var err error
		if m, err = fetchMod(r.ctx, r.game, id); err != nil {
			return Mod{}, err
		}
		for _, c := range r.current {
			if c.Project == m.Project && c.VersionId == m.VersionId {
				m.File, m.source = c.File, nil
			}
		}
		r.fetched[id] = m
	}
	return *m, nil
}

// require adds a mod and those it needs. On error, r.mods may be half changed.
func (r *resolver) require(id string, auto, enabled bool) error {
	m, found := r.mods[id]
	if found && m.Game == r.game {
		m.Auto = m.Auto && auto
		if m.Enabled || !enabled {
			r.mods[id] = m
			return nil
		}
		m.Enabled = true
	} else {
		fresh, err := r.fetch(id)
		if err != nil {
			return err
		}
		fresh.Auto = auto && (!found || m.Auto)
		fresh.Enabled = enabled
		m = fresh
	}
	m.Waiting = false
	if enabled {
		for _, other := range r.mods {
			if other.Enabled && other.Project != m.Project && (m.refuses(other) || other.refuses(m)) {
				return &modProblem{fmt.Sprintf("%s ne marche pas en même temps que %s", m.Title, other.Title)}
			}
		}
	}
	r.mods[id] = m
	for _, need := range m.Needs {
		if err := r.require(need, true, enabled); err != nil {
			return err
		}
	}
	return nil
}

func (m Mod) refuses(other Mod) bool {
	return slices.Contains(m.Conflicts, other.Project) || slices.Contains(m.Conflicts, other.VersionId)
}

// PlanAdd adds a mod of the catalogue, or enables it when it is already there.
func PlanAdd(ctx context.Context, s Server, project string) (*ModPlan, error) {
	game, err := s.GameVersion()
	if err != nil {
		return nil, err
	}
	manual, mods := split(s.Mods)
	r := &resolver{ctx: ctx, game: game, mods: mods, current: s.Mods, fetched: map[string]*Mod{}}
	if err := r.require(project, false, true); err != nil {
		return nil, err
	}
	p := &ModPlan{server: s, game: game, mods: append(manual, slices.Collect(maps.Values(r.mods))...), backup: s.Fabric == ""}
	return p.finish(ctx, false)
}

// PlanEnable turns a mod on, with those it needs.
func PlanEnable(ctx context.Context, s Server, m Mod) (*ModPlan, error) {
	if !m.Manual() {
		return PlanAdd(ctx, s, m.Project)
	}
	p := &ModPlan{server: s, mods: slices.Clone(s.Mods), backup: s.Fabric == ""}
	for i := range p.mods {
		if p.mods[i].File == m.File {
			p.mods[i].Enabled = true
		}
	}
	return p.finish(ctx, false)
}

// PlanDisable turns a mod off, with those which need it.
func PlanDisable(ctx context.Context, s Server, m Mod) (*ModPlan, error) {
	p := &ModPlan{server: s, mods: slices.Clone(s.Mods), backup: true}
	files := s.dependents(m.File)
	for i := range p.mods {
		if files[p.mods[i].File] {
			p.mods[i].Enabled, p.mods[i].Waiting = false, false
		}
	}
	return p.finish(ctx, false)
}

// PlanRemove removes a mod, those which need it and the automatic ones left without use.
func PlanRemove(ctx context.Context, s Server, m Mod) (*ModPlan, error) {
	files := s.dependents(m.File)
	p := &ModPlan{server: s, backup: true}
	for _, other := range s.Mods {
		if !files[other.File] {
			p.mods = append(p.mods, other)
		}
	}
	return p.finish(ctx, false)
}

// PlanUpdate takes the newest version of every mod, for the same Minecraft.
func PlanUpdate(ctx context.Context, s Server) (*ModPlan, error) {
	game, err := s.GameVersion()
	if err != nil {
		return nil, err
	}
	mods, err := renewMods(ctx, s, game)
	if err != nil {
		return nil, err
	}
	p := &ModPlan{server: s, game: game, mods: mods, backup: s.Fabric == ""}
	return p.finish(ctx, true)
}

// PlanVersion changes the version of Minecraft. The mods which do not exist for
// it are turned off, and so are those added by hand since nothing tells if they work.
func PlanVersion(ctx context.Context, s Server, jar string) (*ModPlan, error) {
	p := &ModPlan{server: s, jar: jar, backup: true}
	if len(s.Mods) == 0 {
		return p.finish(ctx, false)
	}
	game, err := gameVersion(path.Join(VersionsPath, jar))
	if err != nil {
		return nil, err
	}
	p.game = game
	if p.mods, err = renewMods(ctx, s, game); err != nil {
		return nil, err
	}
	if old, err := s.GameVersion(); err != nil || old != game {
		for i := range p.mods {
			if p.mods[i].Manual() {
				p.mods[i].Enabled = false
			}
		}
	}
	return p.finish(ctx, true)
}

// renewMods chooses again the version of every mod.
func renewMods(ctx context.Context, s Server, game string) ([]Mod, error) {
	manual, current := split(s.Mods)
	r := &resolver{ctx: ctx, game: game, mods: map[string]Mod{}, current: s.Mods, fetched: map[string]*Mod{}}

	// keep takes back a mod as it is, with those it needs.
	var keep func(m Mod)
	keep = func(m Mod) {
		if _, found := r.mods[m.Project]; found {
			return
		}
		r.mods[m.Project] = m
		for _, id := range m.Needs {
			if need, ok := current[id]; ok {
				keep(need)
			}
		}
	}
	// The enabled mods come first: they decide what the others can be.
	for _, enabled := range []bool{true, false} {
		for _, m := range s.Mods {
			if m.Manual() || m.Auto || (m.Enabled || m.Waiting) != enabled {
				continue
			}
			saved := maps.Clone(r.mods)
			err := r.require(m.Project, false, enabled)
			if err == nil {
				continue
			}
			var problem *modProblem
			if !errors.As(err, &problem) {
				return nil, err
			}
			r.mods = saved
			if m.Game == game {
				keep(m)
			} else if _, found := r.mods[m.Project]; !found {
				m.Enabled, m.Waiting = false, enabled
				r.mods[m.Project] = m
			}
		}
	}
	return append(manual, slices.Collect(maps.Values(r.mods))...), nil
}

// ── Applying a plan ────────────────────────────────────────────────────────

// Apply downloads everything, copies the world if needed, then changes the
// server. When it fails or is canceled, the server stays as it was.
func (p *ModPlan) Apply(ctx context.Context, progress func(done, total int64)) error {
	dir := p.server.Path
	stage := path.Join(dir, ".mods-staging")
	if err := os.RemoveAll(stage); err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	trash := path.Join(stage, "trash")
	for _, d := range []string{trash, path.Join(stage, modsFolder)} {
		if err := os.MkdirAll(d, 0700); err != nil {
			return err
		}
	}

	counter := &progressWriter{report: progress}
	for _, m := range p.mods {
		if m.source != nil {
			counter.total += m.source.Size
		}
	}
	for _, m := range p.mods {
		if m.source != nil {
			if err := downloadMod(ctx, m.source, path.Join(stage, modsFolder, m.File), counter); err != nil {
				return fmt.Errorf("%s : %w", m.Title, err)
			}
		}
	}
	if p.launcherURL != "" {
		if err := downloadFabric(ctx, p.launcherURL, p.game, path.Join(stage, fabricJar)); err != nil {
			return fmt.Errorf("Fabric : %w", err)
		}
	}
	if p.jar != "" {
		if err := copyFile(path.Join(VersionsPath, p.jar), path.Join(stage, "server.jar")); err != nil {
			return err
		}
	}
	if p.backup {
		if err := backupWorld(ctx, p.server); err != nil {
			return fmt.Errorf("le monde n'a pas pu être copié : %w", err)
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return p.commit(stage, trash)
}

// commit only renames files, and puts them back if something goes wrong.
func (p *ModPlan) commit(stage, trash string) (err error) {
	dir := p.server.Path
	mods := path.Join(dir, modsFolder)
	if err := os.MkdirAll(mods, 0755); err != nil {
		return err
	}
	type move struct{ from, to string }
	var moved []move
	defer func() {
		if err != nil {
			for _, m := range slices.Backward(moved) {
				os.Rename(m.to, m.from)
			}
		}
	}()
	rename := func(from, to string) error {
		if _, err := os.Lstat(to); err == nil {
			return fmt.Errorf("le fichier %s existe déjà", path.Base(to))
		}
		if err := os.Rename(from, to); err != nil {
			return err
		}
		moved = append(moved, move{from, to})
		return nil
	}
	fileName := func(m Mod) string {
		if m.Enabled {
			return m.File
		}
		return m.File + disabledSuffix
	}
	// replace puts a file of the stage in the server, or only removes the old one.
	replace := func(name string, add bool) error {
		if _, err := os.Lstat(path.Join(dir, name)); err == nil {
			if err := rename(path.Join(dir, name), path.Join(trash, name)); err != nil {
				return err
			}
		}
		if !add {
			return nil
		}
		return rename(path.Join(stage, name), path.Join(dir, name))
	}

	kept := map[string]Mod{}
	for _, m := range p.mods {
		if m.source == nil {
			kept[m.File] = m
		}
	}
	// The old files leave first: a new one may have the same name.
	for _, old := range p.server.Mods {
		if _, ok := kept[old.File]; !ok {
			if err := rename(path.Join(mods, fileName(old)), path.Join(trash, fileName(old))); err != nil {
				return err
			}
		}
	}
	for _, old := range p.server.Mods {
		if m, ok := kept[old.File]; ok && m.Enabled != old.Enabled {
			if err := rename(path.Join(mods, fileName(old)), path.Join(mods, fileName(m))); err != nil {
				return err
			}
		}
	}
	for _, m := range p.mods {
		if m.source != nil {
			if err := rename(path.Join(stage, modsFolder, m.File), path.Join(mods, fileName(m))); err != nil {
				return err
			}
		}
	}
	if p.launcherURL != "" || p.loader == "" {
		if err := replace(fabricJar, p.loader != ""); err != nil {
			return err
		}
	}
	if p.jar != "" {
		if err := replace("server.jar", true); err != nil {
			return err
		}
	}

	config := LoadServerConfig(path.Join(dir, serverConfigFile))
	if p.jar != "" {
		config.ServerJarFile = p.jar
	}
	config.Fabric, config.FabricGame, config.Mods = p.loader, "", nil
	if p.loader != "" {
		config.FabricGame = p.game
	}
	for _, m := range p.mods {
		if !m.Manual() {
			config.Mods = append(config.Mods, m.ModRecord)
		}
	}
	return saveServerConfig(dir, config)
}

func downloadMod(ctx context.Context, file *modrinthFile, dst string, counter io.Writer) error {
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	hash := sha512.New()
	err = errors.Join(fetch(ctx, downloadClient, file.Url, io.MultiWriter(out, hash, counter)), out.Close())
	if err != nil {
		return err
	}
	if hex.EncodeToString(hash.Sum(nil)) != file.Hashes.Sha512 {
		return errCorrupted
	}
	return nil
}
