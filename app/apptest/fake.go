// Package apptest imitates the sites of Fabric and Modrinth for the tests.
package apptest

import (
	"archive/zip"
	"bytes"
	"crypto/sha512"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"mserverlauncher/app"
)

// Mod is a mod of the fake catalogue.
type Mod struct {
	Id          string
	Client      string // "optional" when empty
	Environment string
	Games       []string
	Number      string // version, "1" when empty
	Needs       []string
	Conflicts   []string
	Corrupted   bool
	JarNeeds    string // name needed by the jar but not declared in the catalogue
}

// Sites are the fake sites. Mods can be changed between two requests.
type Sites struct {
	Mods  map[string]*Mod
	Games []string // versions of Minecraft known by Fabric
}

// Jar returns a zip with one file.
func Jar(name, content string) []byte {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	w, _ := z.Create(name)
	w.Write([]byte(content))
	z.Close()
	return buf.Bytes()
}

func modJar(m *Mod) []byte {
	depends := map[string]string{"minecraft": "*"}
	if m.JarNeeds != "" {
		depends[m.JarNeeds] = "*"
	}
	content, _ := json.Marshal(map[string]any{"name": m.Id, "depends": depends})
	return Jar("fabric.mod.json", string(content))
}

// WriteServerJar writes a fake official server.
func WriteServerJar(t *testing.T, file, game string) {
	t.Helper()
	if err := os.WriteFile(file, Jar("version.json", `{"id":"`+game+`"}`), 0644); err != nil {
		t.Fatal(err)
	}
}

func New(t *testing.T, games []string, mods ...Mod) *Sites {
	s := &Sites{Mods: map[string]*Mod{}, Games: games}
	for _, m := range mods {
		s.Mods[m.Id] = &m
	}
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	reply := func(w http.ResponseWriter, v any) { json.NewEncoder(w).Encode(v) }
	type object = map[string]any

	mux.HandleFunc("/versions/installer", func(w http.ResponseWriter, r *http.Request) {
		reply(w, []object{{"version": "9.1", "stable": false}, {"version": "9.0", "stable": true}})
	})
	mux.HandleFunc("/versions/loader/{game}", func(w http.ResponseWriter, r *http.Request) {
		if !slices.Contains(s.Games, r.PathValue("game")) {
			reply(w, []object{})
			return
		}
		reply(w, []object{{"loader": object{"version": "0.5", "stable": true}}})
	})
	mux.HandleFunc("/versions/loader/{game}/0.5/9.0/server/jar", func(w http.ResponseWriter, r *http.Request) {
		w.Write(Jar("install.properties", "fabric-loader-version=0.5\ngame-version="+r.PathValue("game")+"\n"))
	})

	project := func(m *Mod) object {
		client := m.Client
		if client == "" {
			client = "optional"
		}
		return object{"id": m.Id, "project_id": m.Id, "title": strings.ToUpper(m.Id), "description": "about " + m.Id,
			"client_side": client, "server_side": "required"}
	}
	mux.HandleFunc("/search", func(w http.ResponseWriter, r *http.Request) {
		hits := []object{}
		for _, m := range s.Mods {
			query, facets := r.URL.Query().Get("query"), r.URL.Query().Get("facets")
			listed := !strings.Contains(facets, "project_id:") || strings.Contains(facets, `"project_id:`+m.Id+`"`)
			exists := slices.ContainsFunc(m.Games, func(g string) bool { return strings.Contains(facets, `"versions:`+g+`"`) })
			if strings.Contains(m.Id, query) && listed && exists {
				hits = append(hits, project(m))
			}
		}
		reply(w, object{"hits": hits})
	})
	mux.HandleFunc("/project/{id}", func(w http.ResponseWriter, r *http.Request) {
		if m := s.Mods[r.PathValue("id")]; m != nil {
			reply(w, project(m))
			return
		}
		http.NotFound(w, r)
	})
	mux.HandleFunc("/project/{id}/version", func(w http.ResponseWriter, r *http.Request) {
		m := s.Mods[r.PathValue("id")]
		versions := []object{}
		for _, g := range m.Games {
			if r.URL.Query().Get("game_versions") != `["`+g+`"]` {
				continue
			}
			number := m.Number
			if number == "" {
				number = "1"
			}
			deps := []object{}
			for _, id := range m.Needs {
				deps = append(deps, object{"project_id": id, "dependency_type": "required"})
			}
			for _, id := range m.Conflicts {
				deps = append(deps, object{"project_id": id, "dependency_type": "incompatible"})
			}
			name := fmt.Sprintf("%s-%s-%s.jar", m.Id, g, number)
			jar := modJar(m)
			hash := fmt.Sprintf("%x", sha512.Sum512(jar))
			if m.Corrupted {
				hash = "bad"
			}
			versions = append(versions, object{"id": name, "project_id": m.Id, "version_number": number, "version_type": "release",
				"environment": m.Environment, "dependencies": deps, "files": []object{{"url": srv.URL + "/file/" + m.Id,
					"filename": "../../" + name, "primary": true, "size": len(jar), "hashes": object{"sha512": hash}}}})
		}
		reply(w, versions)
	})
	mux.HandleFunc("/file/{id}", func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(modJar(s.Mods[r.PathValue("id")])))
	})

	oldFabric, oldModrinth := app.FabricURL, app.ModrinthURL
	app.FabricURL, app.ModrinthURL = srv.URL, srv.URL
	t.Cleanup(func() {
		srv.Close()
		app.FabricURL, app.ModrinthURL = oldFabric, oldModrinth
	})
	return s
}
