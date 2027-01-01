package app

import (
	"encoding/json"
	"os"
	"path"
	"slices"
	"sort"
	"strings"
)

const (
	modsFolder     = "mods"
	disabledSuffix = ".disabled"
)

// ModRecord is what mserverlauncher.json remembers of a mod installed from the catalogue.
type ModRecord struct {
	Project     string   `json:"project"`
	Title       string   `json:"title"`
	Description string   `json:"description,omitempty"`
	VersionId   string   `json:"version_id"`
	Version     string   `json:"version"`
	Game        string   `json:"game"`           // version of Minecraft it was chosen for
	File        string   `json:"file"`           // without ".disabled"
	Auto        bool     `json:"auto,omitempty"` // only installed because others need it
	Needs       []string `json:"needs,omitempty"`
	Conflicts   []string `json:"conflicts,omitempty"` // ids of mods or of versions
	// Waiting is a mod turned off until it exists for this version of Minecraft.
	Waiting bool `json:"waiting,omitempty"`
}

// Mod is a jar of the mods folder. The folder tells which mods are there and
// enabled, the record only completes it. Jars added by hand have no Project.
type Mod struct {
	ModRecord
	Enabled bool

	source *modrinthFile // where to download it, nil when already there
}

// Manual tells that the jar was added by hand.
func (m Mod) Manual() bool { return m.Project == "" }

func loadMods(serverDir string, records []ModRecord) []Mod {
	var mods []Mod
	entries, _ := os.ReadDir(path.Join(serverDir, modsFolder))
	for _, e := range entries {
		file, disabled := strings.CutSuffix(e.Name(), disabledSuffix)
		if e.IsDir() || !strings.HasSuffix(file, ".jar") {
			continue
		}
		m := Mod{Enabled: !disabled}
		if i := slices.IndexFunc(records, func(r ModRecord) bool { return r.File == file }); i >= 0 {
			m.ModRecord = records[i]
		} else {
			m.ModRecord = manualRecord(path.Join(serverDir, modsFolder, e.Name()), file)
		}
		mods = append(mods, m)
	}
	sortMods(mods)
	return mods
}

func manualRecord(jar, file string) ModRecord {
	r := ModRecord{File: file, Title: cleanText(strings.TrimSuffix(file, ".jar"))}
	var info struct {
		Name        string `json:"name"`
		Version     string `json:"version"`
		Description string `json:"description"`
	}
	if content, err := readZipFile(jar, "fabric.mod.json"); err == nil && json.Unmarshal(content, &info) == nil {
		if name := cleanText(info.Name); name != "" {
			r.Title = name
		}
		r.Version, r.Description = cleanText(info.Version), cleanText(info.Description)
	}
	return r
}

// sortMods puts the mods chosen by the user first.
func sortMods(mods []Mod) {
	sort.SliceStable(mods, func(i, j int) bool {
		if mods[i].Auto != mods[j].Auto {
			return !mods[i].Auto
		}
		return strings.ToLower(mods[i].Title) < strings.ToLower(mods[j].Title)
	})
}

// EnabledMods counts the enabled mods chosen by the user.
func (s Server) EnabledMods() int {
	n := 0
	for _, m := range s.Mods {
		if m.Enabled && !m.Auto {
			n++
		}
	}
	return n
}

// NeededBy returns the mods which directly need m.
func (s Server) NeededBy(m Mod) []Mod {
	var users []Mod
	for _, other := range s.Mods {
		if !m.Manual() && slices.Contains(other.Needs, m.Project) {
			users = append(users, other)
		}
	}
	return users
}

// dependents returns the files of the mod and of all those which cannot work without it.
func (s Server) dependents(file string) map[string]bool {
	files := map[string]bool{}
	var visit func(m Mod)
	visit = func(m Mod) {
		if files[m.File] {
			return
		}
		files[m.File] = true
		for _, user := range s.NeededBy(m) {
			visit(user)
		}
	}
	for _, m := range s.Mods {
		if m.File == file {
			visit(m)
		}
	}
	return files
}

// tidyMods removes the automatic mods which are not needed any more, and only
// enables those needed by an enabled mod.
func tidyMods(mods []Mod) []Mod {
	needed, active := map[string]bool{}, map[string]bool{}
	byProject := map[string]Mod{}
	for _, m := range mods {
		if !m.Manual() {
			byProject[m.Project] = m
		}
	}
	var visit func(m Mod, seen map[string]bool)
	visit = func(m Mod, seen map[string]bool) {
		for _, id := range m.Needs {
			if !seen[id] {
				seen[id] = true
				visit(byProject[id], seen)
			}
		}
	}
	for _, m := range mods {
		if !m.Auto {
			visit(m, needed)
			if m.Enabled {
				visit(m, active)
			}
		}
	}
	var kept []Mod
	for _, m := range mods {
		if m.Auto {
			if !needed[m.Project] {
				continue
			}
			m.Enabled = active[m.Project]
		}
		kept = append(kept, m)
	}
	sortMods(kept)
	return kept
}
