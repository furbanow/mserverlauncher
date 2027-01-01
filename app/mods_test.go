package app_test

import (
	"context"
	"os"
	"path"
	"reflect"
	"strings"
	"testing"
	"time"

	"mserverlauncher/app"
	"mserverlauncher/app/apptest"
)

var both = []string{"1.0", "2.0"}

func setup(t *testing.T) {
	t.Helper()
	app.SetDataDir(t.TempDir())
	if _, err := app.LoadConfig(); err != nil {
		t.Fatal(err)
	}
	apptest.WriteServerJar(t, path.Join(app.VersionsPath, "v1.jar"), "1.0")
	apptest.WriteServerJar(t, path.Join(app.VersionsPath, "v2.jar"), "2.0")
	s := app.Server{Path: path.Join(app.ServersPath, "srv"), Version: "v1.jar",
		Properties: app.ParseServerPropertiesString(app.DefaultServerPropertiesContent)}
	if err := app.CreateServer(app.Config{}, s); err != nil {
		t.Fatal(err)
	}
}

func server() app.Server { return *app.LoadServers(app.Config{})[0] }

func mod(t *testing.T, title string) app.Mod {
	t.Helper()
	for _, m := range server().Mods {
		if m.Title == title {
			return m
		}
	}
	t.Fatalf("no mod %s in %v", title, state())
	return app.Mod{}
}

// state describes the mods: "-" is disabled, "*" automatic.
func state() string {
	var out []string
	for _, m := range server().Mods {
		text := m.Title
		if m.Auto {
			text = "*" + text
		}
		if !m.Enabled {
			text = "-" + text
		}
		out = append(out, text)
	}
	return strings.Join(out, " ")
}

func apply(t *testing.T, p *app.ModPlan, err error) *app.ModPlan {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Apply(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path.Join(server().Path, ".mods-staging")); err == nil {
		t.Error("staging folder left behind")
	}
	return p
}

func add(t *testing.T, id string) *app.ModPlan {
	t.Helper()
	p, err := app.PlanAdd(context.Background(), server(), id)
	return apply(t, p, err)
}

func expect(t *testing.T, want string) {
	t.Helper()
	if got := state(); got != want {
		t.Errorf("mods = %q, want %q", got, want)
	}
}

func files(dir string) []string {
	var names []string
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func TestAddAndRemoveWithDependencies(t *testing.T) {
	setup(t)
	// lib and base need each other.
	apptest.New(t, both, apptest.Mod{Id: "a", Games: both, Needs: []string{"lib"}}, apptest.Mod{Id: "b", Games: both, Needs: []string{"base"}},
		apptest.Mod{Id: "lib", Games: both, Needs: []string{"base"}}, apptest.Mod{Id: "base", Games: both, Needs: []string{"lib"}})
	ctx := context.Background()

	if p := add(t, "a"); !reflect.DeepEqual(p.Added, []string{"BASE", "LIB"}) {
		t.Errorf("Added = %v", p.Added)
	}
	expect(t, "A *BASE *LIB")
	if s := server(); s.Fabric != "0.5" || s.Version != "v1.jar" {
		t.Errorf("fabric = %q, version = %q", s.Fabric, s.Version)
	}
	add(t, "b")
	expect(t, "A B *BASE *LIB")

	p, err := app.PlanDisable(ctx, server(), mod(t, "A"))
	apply(t, p, err)
	expect(t, "-A B *BASE *LIB")
	p, err = app.PlanDisable(ctx, server(), mod(t, "B"))
	apply(t, p, err)
	expect(t, "-A -B -*BASE -*LIB")
	p, err = app.PlanEnable(ctx, server(), mod(t, "A"))
	apply(t, p, err)
	expect(t, "A -B *BASE *LIB")

	p, err = app.PlanRemove(ctx, server(), mod(t, "A"))
	apply(t, p, err)
	expect(t, "-B -*BASE -*LIB")
	// Removing what B needs removes B, and the server is an official one again.
	p, err = app.PlanRemove(ctx, server(), mod(t, "LIB"))
	apply(t, p, err)
	expect(t, "")
	if s := server(); s.Fabric != "" || s.Version != "v1.jar" {
		t.Errorf("fabric = %q, version = %q", s.Fabric, s.Version)
	}
	if _, err := os.Stat(path.Join(server().Path, "fabric-server.jar")); err == nil {
		t.Error("fabric-server.jar is still there")
	}
}

func TestRefusedMods(t *testing.T) {
	setup(t)
	apptest.New(t, both,
		apptest.Mod{Id: "ok", Games: both},
		apptest.Mod{Id: "client", Games: both, Client: "required"},
		apptest.Mod{Id: "wrong", Games: both, Environment: "client_and_server"},
		apptest.Mod{Id: "precise", Games: both, Client: "required", Environment: "server_only"},
		apptest.Mod{Id: "indirect", Games: both, Needs: []string{"client"}},
		apptest.Mod{Id: "future", Games: []string{"2.0"}},
		apptest.Mod{Id: "enemy", Games: both, Conflicts: []string{"ok"}},
		apptest.Mod{Id: "broken", Games: both, Corrupted: true})
	add(t, "ok")
	add(t, "precise") // the environment of the version wins
	for id, want := range map[string]string{"client": "chez les joueurs", "wrong": "chez les joueurs", "indirect": "chez les joueurs",
		"future": "pas encore disponible", "enemy": "en même temps", "missing": "n'existe plus"} {
		if _, err := app.PlanAdd(context.Background(), server(), id); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", id, err)
		}
	}

	before := files(server().Path)
	p, err := app.PlanAdd(context.Background(), server(), "broken")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Apply(context.Background(), nil); err == nil {
		t.Error("expected a checksum error")
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if err := p.Apply(canceled, nil); err == nil {
		t.Error("expected a cancelation")
	}
	if got := files(server().Path); !reflect.DeepEqual(got, before) {
		t.Errorf("files = %v, want %v", got, before)
	}
	expect(t, "OK PRECISE")

	found, err := app.SearchMods(context.Background(), "1.0", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range found {
		if m.Id == "client" || m.Id == "future" {
			t.Errorf("%s should not be found", m.Id)
		}
	}
}

func TestFailedCommitIsUndone(t *testing.T) {
	setup(t)
	sites := apptest.New(t, both, apptest.Mod{Id: "a", Games: both}, apptest.Mod{Id: "b", Games: both})
	add(t, "a")
	sites.Mods["a"].Number = "2"
	p, err := app.PlanUpdate(context.Background(), server())
	if err != nil {
		t.Fatal(err)
	}
	// A file appears meanwhile where the new one goes.
	blocker := path.Join(server().Path, "mods", "a-1.0-2.jar")
	os.WriteFile(blocker, nil, 0644)
	if err := p.Apply(context.Background(), nil); err == nil {
		t.Fatal("expected an error")
	}
	os.Remove(blocker)
	expect(t, "A")
	if v := mod(t, "A").Version; v != "1" {
		t.Errorf("version = %s", v)
	}
}

func TestUpdateAndVersionChange(t *testing.T) {
	setup(t)
	sites := apptest.New(t, both, apptest.Mod{Id: "a", Games: both}, apptest.Mod{Id: "late", Games: []string{"1.0"}, Needs: []string{"lib"}},
		apptest.Mod{Id: "off", Games: both}, apptest.Mod{Id: "lib", Games: both})
	ctx := context.Background()
	for _, id := range []string{"a", "late", "off"} {
		add(t, id)
	}
	p, err := app.PlanDisable(ctx, server(), mod(t, "OFF"))
	apply(t, p, err)
	if p, err := app.PlanUpdate(ctx, server()); err != nil || !p.Empty() {
		t.Errorf("nothing to update: %+v, %v", p, err)
	}
	os.WriteFile(path.Join(server().Path, "mods", "hand.jar"), apptest.Jar("fabric.mod.json", `{"name":"Hand","version":"3"}`), 0644)
	expect(t, "A Hand LATE -OFF *LIB")

	p, err = app.PlanVersion(ctx, server(), "v2.jar")
	apply(t, p, err)
	expect(t, "A -Hand -LATE -OFF")
	if !reflect.DeepEqual(p.Disabled, []string{"Hand", "LATE"}) || !reflect.DeepEqual(p.Updated, []string{"A", "OFF"}) {
		t.Errorf("Disabled = %v, Updated = %v", p.Disabled, p.Updated)
	}
	s := server()
	if game, _ := s.GameVersion(); game != "2.0" || s.Version != "v2.jar" || s.Fabric == "" || !mod(t, "LATE").Waiting {
		t.Errorf("server = %+v", s)
	}
	if _, err := app.PlanEnable(ctx, server(), mod(t, "LATE")); err == nil {
		t.Error("LATE does not exist yet")
	}

	// It comes back with an update once it exists, but OFF stays off.
	sites.Mods["late"].Games = both
	p, err = app.PlanUpdate(ctx, server())
	apply(t, p, err)
	expect(t, "A -Hand LATE -OFF *LIB")
	if !reflect.DeepEqual(p.Reenabled, []string{"LATE"}) {
		t.Errorf("Reenabled = %v", p.Reenabled)
	}

	sites.Games = []string{"2.0"}
	if _, err := app.PlanVersion(ctx, server(), "v1.jar"); err == nil {
		t.Error("expected an error when Fabric does not exist")
	}
}

func TestBackups(t *testing.T) {
	setup(t)
	apptest.New(t, both, apptest.Mod{Id: "a", Games: both})
	backups := path.Join(app.BackupsPath, "srv")
	add(t, "a")
	if got := files(backups); got != nil {
		t.Errorf("there is no world yet: %v", got)
	}

	world := path.Join(server().Path, "world")
	os.MkdirAll(path.Join(world, "region"), 0755)
	os.WriteFile(path.Join(world, "region", "r.mca"), []byte("blocks"), 0644)
	os.WriteFile(path.Join(world, "session.lock"), nil, 0644)
	for _, name := range []string{"2001-01-01_00-00-00", "2001-01-02_00-00-00", "2001-01-03_00-00-00", "mine"} {
		os.MkdirAll(path.Join(backups, name), 0755)
	}
	old := time.Now().Add(-time.Hour)
	for _, f := range []string{"region/r.mca", "region", "."} {
		os.Chtimes(path.Join(world, f), old, old)
	}
	ctx := context.Background()
	p, err := app.PlanDisable(ctx, server(), mod(t, "A"))
	apply(t, p, err)
	got := files(backups)
	if len(got) != 4 || got[0] != "2001-01-02_00-00-00" || got[3] != "mine" {
		t.Fatalf("backups = %v", got)
	}
	saved := path.Join(backups, got[2], "world")
	if content, _ := os.ReadFile(path.Join(saved, "region", "r.mca")); string(content) != "blocks" {
		t.Errorf("content = %q", content)
	}
	if _, err := os.Stat(path.Join(saved, "session.lock")); err == nil {
		t.Error("session.lock was copied")
	}
	// The world did not change: no other copy.
	p, err = app.PlanRemove(ctx, server(), mod(t, "A"))
	apply(t, p, err)
	if again := files(backups); !reflect.DeepEqual(again, got) {
		t.Errorf("backups = %v, want %v", again, got)
	}
}

func TestUndeclaredNeeds(t *testing.T) {
	setup(t)
	apptest.New(t, both, apptest.Mod{Id: "a", Games: both, JarNeeds: "fabric-lifecycle-events-v1"},
		apptest.Mod{Id: "k", Games: both, JarNeeds: "fabric-language-kotlin"}, apptest.Mod{Id: "other", Games: both, JarNeeds: "fabricloader"},
		apptest.Mod{Id: "P7dR8mSH", Games: both, JarNeeds: "fabric-api-base"}, apptest.Mod{Id: "Ha28R6CL", Games: both})
	add(t, "other")
	expect(t, "OTHER")
	add(t, "a")
	expect(t, "A OTHER *P7DR8MSH")
	add(t, "k")
	expect(t, "A K OTHER *HA28R6CL *P7DR8MSH")
}
