package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// ModrinthURL is the catalogue of mods. It is a variable so that tests can replace it.
var ModrinthURL = "https://api.modrinth.com/v2"

// ModInfo describes a mod of the catalogue.
type ModInfo struct {
	Id          string
	Title       string
	Description string
	Downloads   int
}

type modrinthProject struct {
	Id          string `json:"id"`
	ProjectId   string `json:"project_id"` // in search results
	Title       string `json:"title"`
	Description string `json:"description"`
	Client      string `json:"client_side"`
	Server      string `json:"server_side"`
	// Environment is more precise than the two sides, but not always filled in.
	Environment []string `json:"environment"`
	Categories  []string `json:"display_categories"`
	Downloads   int      `json:"downloads"`
}

type modrinthVersion struct {
	Id           string `json:"id"`
	ProjectId    string `json:"project_id"`
	Number       string `json:"version_number"`
	Type         string `json:"version_type"`
	Environment  string `json:"environment"`
	Dependencies []struct {
		ProjectId string `json:"project_id"`
		VersionId string `json:"version_id"`
		Type      string `json:"dependency_type"`
	} `json:"dependencies"`
	Files []modrinthFile `json:"files"`
}

type modrinthFile struct {
	Url     string `json:"url"`
	Name    string `json:"filename"`
	Primary bool   `json:"primary"`
	Size    int64  `json:"size"`
	Hashes  struct {
		Sha512 string `json:"sha512"`
	} `json:"hashes"`
}

// The environments where players keep their normal Minecraft.
var serverEnvironments = []string{"server_only", "dedicated_server_only", "server_only_client_optional",
	"client_or_server", "client_or_server_prefers_both"}

func (p modrinthProject) serverOnly() bool {
	return (p.Client == "optional" || p.Client == "unsupported") && (p.Server == "required" || p.Server == "optional")
}

// known tells whether an environment says something.
func known(env string) bool { return env != "" && env != "unknown" }

// file returns the jar of a version.
func (v modrinthVersion) file() (modrinthFile, bool) {
	var found *modrinthFile
	for i, f := range v.Files {
		if strings.HasSuffix(f.Name, ".jar") && (found == nil || f.Primary && !found.Primary) {
			found = &v.Files[i]
		}
	}
	if found == nil {
		return modrinthFile{}, false
	}
	f := *found
	f.Name = path.Base(strings.ReplaceAll(f.Name, `\`, "/"))
	return f, !strings.HasPrefix(f.Name, ".")
}

// cleanText removes what could break the screen from texts written by others.
func cleanText(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		case !unicode.IsPrint(r):
			return -1
		}
		return r
	}, s))
}

func modrinthGet(ctx context.Context, endpoint string, query url.Values, dest interface{}) error {
	u := ModrinthURL + endpoint
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	return getJSONContext(ctx, u, dest)
}

func searchModrinth(ctx context.Context, query string, limit int, facets [][]string) ([]modrinthProject, error) {
	f, _ := json.Marshal(facets)
	var result struct {
		Hits []modrinthProject `json:"hits"`
	}
	err := modrinthGet(ctx, "/search", url.Values{"query": {query}, "limit": {strconv.Itoa(limit)}, "facets": {string(f)}}, &result)
	return result.Hits, err
}

func toModInfos(projects []modrinthProject, keep func(modrinthProject) bool) []ModInfo {
	var mods []ModInfo
	for _, p := range projects {
		if keep(p) {
			mods = append(mods, ModInfo{p.ProjectId, cleanText(p.Title), cleanText(p.Description), p.Downloads})
		}
	}
	return mods
}

// SearchMods finds the mods which only need to be on the server.
func SearchMods(ctx context.Context, game, query string) ([]ModInfo, error) {
	hits, err := searchModrinth(ctx, query, 50, [][]string{
		{"project_type:mod"}, {"categories:fabric"}, {"versions:" + game},
		{"client_side:optional", "client_side:unsupported"},
		{"server_side:required", "server_side:optional"},
	})
	if err != nil {
		return nil, err
	}
	// The site also returns mods which do not match the sides asked for.
	return toModInfos(hits, func(p modrinthProject) bool {
		if !p.serverOnly() || slices.Contains(p.Categories, "library") {
			return false
		}
		env := slices.DeleteFunc(slices.Clone(p.Environment), func(e string) bool { return !known(e) })
		return len(env) == 0 || slices.ContainsFunc(env, func(e string) bool { return slices.Contains(serverEnvironments, e) })
	}), nil
}

// LookupMods returns the mods of the list which exist for a version of Minecraft.
func LookupMods(ctx context.Context, game string, ids []string) ([]ModInfo, error) {
	var projects []string
	for _, id := range ids {
		projects = append(projects, "project_id:"+id)
	}
	hits, err := searchModrinth(ctx, "", 100, [][]string{projects, {"categories:fabric"}, {"versions:" + game}})
	if err != nil {
		return nil, err
	}
	return toModInfos(hits, func(modrinthProject) bool { return true }), nil
}

// modProblem is a mod which cannot be used, unlike a network error.
type modProblem struct{ text string }

func (e *modProblem) Error() string { return e.text }

// fetchMod finds the version of a mod to install, and refuses the mods needed by players too.
func fetchMod(ctx context.Context, game, id string) (*Mod, error) {
	var p modrinthProject
	if err := modrinthGet(ctx, "/project/"+url.PathEscape(id), nil, &p); err != nil {
		if notFound(err) {
			return nil, &modProblem{"un des mods n'existe plus"}
		}
		return nil, err
	}
	title := cleanText(p.Title)
	var versions []modrinthVersion
	g, _ := json.Marshal([]string{game})
	if err := modrinthGet(ctx, "/project/"+url.PathEscape(id)+"/version",
		url.Values{"loaders": {`["fabric"]`}, "game_versions": {string(g)}}, &versions); err != nil && !notFound(err) {
		return nil, err
	}
	version, file, ok := bestVersion(versions)
	if !ok {
		return nil, &modProblem{fmt.Sprintf("%s n'est pas encore disponible pour Minecraft %s", title, game)}
	}
	allowed := p.serverOnly()
	if known(version.Environment) {
		allowed = slices.Contains(serverEnvironments, version.Environment)
	}
	if !allowed {
		return nil, &modProblem{title + " doit aussi être installé chez les joueurs"}
	}

	m := &Mod{ModRecord: ModRecord{Project: p.Id, Title: title, Description: cleanText(p.Description),
		VersionId: version.Id, Version: cleanText(version.Number), Game: game, File: file.Name}, source: &file}
	for _, d := range version.Dependencies {
		switch d.Type {
		case "required":
			if d.ProjectId == "" && d.VersionId != "" {
				var v modrinthVersion
				if err := modrinthGet(ctx, "/version/"+url.PathEscape(d.VersionId), nil, &v); err != nil && !notFound(err) {
					return nil, err
				}
				d.ProjectId = v.ProjectId
			}
			if d.ProjectId == "" {
				return nil, &modProblem{title + " a besoin d'un autre mod qui est introuvable"}
			}
			m.Needs = append(m.Needs, d.ProjectId)
		case "incompatible":
			if d.VersionId != "" {
				m.Conflicts = append(m.Conflicts, d.VersionId)
			} else if d.ProjectId != "" {
				m.Conflicts = append(m.Conflicts, d.ProjectId)
			}
		}
	}
	implied, err := needsInJar(ctx, file)
	if err != nil {
		return nil, err
	}
	for _, need := range implied {
		if need != m.Project && !slices.Contains(m.Needs, need) {
			m.Needs = append(m.Needs, need)
		}
	}
	return m, nil
}

// bestVersion returns the newest stable version, or else the newest beta, or else the newest alpha.
func bestVersion(versions []modrinthVersion) (modrinthVersion, modrinthFile, bool) {
	for _, kind := range []string{"release", "beta", "alpha"} {
		for _, v := range versions { // newest first
			if f, ok := v.file(); ok && v.Type == kind {
				return v, f, true
			}
		}
	}
	return modrinthVersion{}, modrinthFile{}, false
}
