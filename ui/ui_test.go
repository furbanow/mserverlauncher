package ui

import (
	"os"
	"path"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"mserverlauncher/app"
	"mserverlauncher/app/apptest"
)

// A server which answers to its console like Minecraft.
const fakeJava = `#!/bin/sh
echo '[12:00:00] [Server thread/INFO]: Done (1.0s)! For help, type "help"'
while read -r line; do
  echo "[12:00:01] [Server thread/INFO]: got <$line>"
  [ "$line" = stop ] && exit 0
  [ "$line" = crash ] && exit 3
done
`

// driver runs a Model like Bubble Tea would.
type driver struct {
	t    *testing.T
	m    *Model
	msgs chan tea.Msg
	quit bool
}

func newDriver(t *testing.T, names ...string) *driver {
	dir := t.TempDir()
	app.SetDataDir(path.Join(dir, "data"))
	config, err := app.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	java := path.Join(dir, "java")
	os.WriteFile(java, []byte(fakeJava), 0755)
	oldJava := app.JavaPath
	app.JavaPath = java
	os.WriteFile(path.Join(app.VersionsPath, "server_1.0.jar"), []byte("1"), 0644)
	os.WriteFile(path.Join(app.VersionsPath, "server_2.0.jar"), []byte("2"), 0644)
	for _, name := range names {
		s := app.Server{Path: path.Join(app.ServersPath, name), Version: "server_1.0.jar",
			Properties: app.ParseServerPropertiesString(app.DefaultServerPropertiesContent)}
		s.SetName(name)
		if err := app.CreateServer(config, s); err != nil {
			t.Fatal(err)
		}
	}
	d := &driver{t: t, m: New(config), msgs: make(chan tea.Msg, 100)}
	t.Cleanup(func() {
		d.m.Shutdown()
		app.JavaPath = oldJava
	})
	d.m.fetching = false // the real list of versions is never fetched
	d.update(tea.WindowSizeMsg{Width: 110, Height: 30})
	return d
}

func (d *driver) update(msg tea.Msg) {
	switch msg := msg.(type) {
	case nil:
		return
	case tea.QuitMsg:
		d.quit = true
		return
	case tea.BatchMsg:
		for _, c := range msg {
			d.run(c)
		}
		return
	}
	_, cmd := d.m.Update(msg)
	d.run(cmd)
}

func (d *driver) run(cmd tea.Cmd) {
	if cmd != nil {
		go func() { d.msgs <- cmd() }()
	}
}

func (d *driver) key(keys ...string) {
	special := map[string]tea.KeyType{"enter": tea.KeyEnter, "esc": tea.KeyEsc, "tab": tea.KeyTab,
		"up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight, "ctrl+u": tea.KeyCtrlU}
	for _, k := range keys {
		if t, ok := special[k]; ok {
			d.update(tea.KeyMsg{Type: t})
		} else {
			d.update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)})
		}
	}
}

func (d *driver) wait(what string, ok func() bool) {
	d.t.Helper()
	timeout := time.After(5 * time.Second)
	for !ok() {
		select {
		case msg := <-d.msgs:
			d.update(msg)
		case <-timeout:
			d.t.Fatalf("timeout waiting for %s:\n%s", what, d.screen())
		}
	}
}

func (d *driver) screen() string { return ansi.Strip(d.m.View()) }

func (d *driver) expect(text string) {
	d.t.Helper()
	d.wait(text, func() bool { return strings.Contains(d.screen(), text) })
}

func TestCreateServerWithKeys(t *testing.T) {
	d := newDriver(t)
	d.expect("créer ton premier serveur")
	d.key("n", "enter", "enter", "enter", "enter", "enter")
	d.expect("Donne un nom")
	d.key("up", "up", "up", "up", "Mon été", "enter") // name
	d.key("enter")                                    // version
	d.key("right", "enter")                           // creative: no difficulty
	d.key("42", "enter")
	d.expect("Mon été est créé")
	s := d.m.server()
	if s.Name() != "Mon été" || s.GameMode() != "creative" || s.Properties["level-seed"] != "42" || s.Version != "server_2.0.jar" {
		t.Errorf("server = %+v", s)
	}
}

func TestStartCommandStop(t *testing.T) {
	d := newDriver(t, "alpha", "beta")
	d.key("down", "enter")
	d.expect("beta est prêt")
	d.key("j")
	d.expect("got <time set day>")
	d.key("enter", "q", "enter", "esc") // typed in the command, does not quit
	d.expect("got <q>")
	d.key("a")
	d.expect("beta est arrêté")
	if d.m.runningCount() != 0 {
		t.Error("still running")
	}
}

func TestCrashIsReported(t *testing.T) {
	d := newDriver(t, "alpha")
	d.key("enter")
	d.expect("alpha est prêt")
	d.key("enter", "crash", "enter")
	d.expect("arrêté par une erreur")
}

func TestQuitStopsServers(t *testing.T) {
	d := newDriver(t, "alpha")
	d.key("enter")
	d.expect("alpha est prêt")
	d.key("q")
	d.expect("encore en marche")
	d.key("enter") // "Non" is selected first
	if d.m.quitting {
		t.Fatal("quit without confirmation")
	}
	d.key("q", "o")
	d.wait("the end", func() bool { return d.quit })
	if d.m.runningCount() != 0 {
		t.Error("still running")
	}
}

func TestSettings(t *testing.T) {
	d := newDriver(t, "alpha", "beta")
	d.key("e", "down", "right")
	d.expect("RÉGLAGES DE alpha")
	onDisk := func() *app.Server { return app.LoadServers(app.Config{})[0] }
	if got := onDisk().GameMode(); got != "creative" {
		t.Errorf("gamemode = %q", got)
	}
	d.key("down", "right") // hard -> hardcore
	if got := onDisk().Difficulty(); got != "hardcore" {
		t.Errorf("difficulty = %q", got)
	}

	list, _ := settingsOf(d.m.server())
	for i, st := range list {
		if st.key == "server-port" {
			d.m.settings.cur.pos = i
		}
	}
	d.key("enter", "ctrl+u", "55556", "enter")
	d.expect("déjà pris par beta")
	d.key("ctrl+u", "55600", "enter")
	// The servers are sorted by port: the same one stays selected.
	if s := d.m.server(); s.Name() != "alpha" || s.Port() != 55600 || d.m.sel.pos != 1 {
		t.Errorf("selected %q port %d at %d", s.Name(), s.Port(), d.m.sel.pos)
	}
}

func TestChangeVersion(t *testing.T) {
	d := newDriver(t, "alpha")
	d.key("v", "up", "enter")
	d.expect("utilise maintenant 2.0")
	jar, _ := os.ReadFile(path.Join(d.m.server().Path, "server.jar"))
	if string(jar) != "2" || d.m.server().Version != "server_2.0.jar" {
		t.Errorf("jar = %q, version = %q", jar, d.m.server().Version)
	}
}

func TestScreensFit(t *testing.T) {
	d := newDriver(t, "alpha", strings.Repeat("long ", 12))
	d.key("enter")
	d.expect("alpha est prêt")
	for _, size := range [][2]int{{80, 24}, {110, 30}, {200, 60}, {40, 12}} {
		d.update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		for tab := 0; tab < tabCount; tab++ {
			d.m.setTab(tab)
			if w, h := lipgloss.Size(d.m.View()); w > size[0] || h > size[1] {
				t.Errorf("tab %d at %v: %dx%d", tab, size, w, h)
			}
		}
	}
}

func TestHelpFits(t *testing.T) {
	d := newDriver(t)
	for _, size := range [][2]int{{80, 24}, {110, 30}, {40, 12}} {
		if w, h := lipgloss.Size(helpModal{}.View(d.m, size[0], size[1])); w > size[0] || h > size[1] {
			t.Errorf("help at %v: %dx%d", size, w, h)
		}
	}
	if help := ansi.Strip(helpModal{}.View(d.m, 80, 24)); !strings.Contains(help, "mettre à jour") {
		t.Errorf("help is cut:\n%s", help)
	}
}

func TestMods(t *testing.T) {
	d := newDriver(t, "alpha")
	games := []string{"1.0"}
	apptest.New(t, games, apptest.Mod{Id: "Fb4jn8m6", Games: games}, // FallingTree
		apptest.Mod{Id: "treasure", Games: games, Needs: []string{"lib"}}, apptest.Mod{Id: "lib", Games: games})
	apptest.WriteServerJar(t, path.Join(d.m.server().Path, "server.jar"), "1.0")
	apptest.WriteServerJar(t, path.Join(app.VersionsPath, "server_2.0.jar"), "1.0")

	d.key("m")
	d.expect("n'ont rien à installer")
	d.key("n")
	d.expect("Coupe un arbre entier") // suggested
	d.key("enter")
	d.expect("est ajouté")
	d.key("n")
	d.expect("✓ FallingTree")
	d.key("treas")
	d.expect("about treasure")
	d.key("enter")
	d.expect("TREASURE est ajouté, avec LIB")
	d.expect("pour TREASURE")

	d.key("end", "x") // LIB
	d.expect("est utilisé par TREASURE")
	d.key("esc", "up", "right")
	d.expect("Désactivé : TREASURE")
	d.key("right")
	d.expect("TREASURE est activé")

	d.key("1", "enter")
	d.expect("alpha est prêt")
	d.key("5", "x")
	d.expect("Arrête d'abord le serveur")
	d.key("4", "a")
	d.expect("alpha est arrêté")

	d.key("1", "v", "up", "enter")
	d.expect("Tous les mods activés existent")
	d.key("o")
	d.expect("utilise maintenant 2.0")

	d.key("5", "end", "up", "x", "o")
	d.expect("Retiré : TREASURE, LIB")
	if s := d.m.server(); len(s.Mods) != 1 || s.EnabledMods() != 1 {
		t.Errorf("mods = %+v", s.Mods)
	}
	for _, size := range [][2]int{{80, 24}, {110, 30}, {40, 12}} {
		d.update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		if w, h := lipgloss.Size(d.m.View()); w > size[0] || h > size[1] {
			t.Errorf("mods at %v: %dx%d", size, w, h)
		}
	}
}

func TestDeleteServer(t *testing.T) {
	d := newDriver(t, "alpha", "beta")
	dir := d.m.server().Path
	exists := func() bool { _, err := os.Stat(dir); return err == nil }

	d.key("enter")
	d.expect("alpha est prêt")
	d.key("1", "x")
	d.expect("Arrête d'abord le serveur")
	d.key("4", "a")
	d.expect("alpha est arrêté")

	d.key("1", "x")
	d.expect("Supprimer alpha ?")
	d.key("enter")
	d.expect("Écris yes pour supprimer")
	d.key("o", "enter")
	d.expect("Écris yes pour supprimer")
	d.key("esc")
	if !exists() {
		t.Fatal("deleted without confirmation")
	}
	d.key("x", "yes", "enter")
	d.expect("alpha est supprimé")
	if exists() || len(d.m.servers) != 1 || d.m.server().Name() != "beta" {
		t.Errorf("servers = %v", d.m.servers)
	}
	if err := app.DeleteServer(app.Server{Path: app.ServersPath}); err == nil {
		t.Error("only the folder of a server can be deleted")
	}
}
