package app

import (
	"os"
	"path"
	"strings"
	"testing"
)

func TestPropertiesRoundTrip(t *testing.T) {
	file := path.Join(t.TempDir(), "server.properties")
	props := map[string]string{"motd": `L'été #1 : a=b \o/ !`, "level-type": "minecraft:normal", "empty": "", "space": " x"}
	if err := SaveServerPropertiesFile(props, file); err != nil {
		t.Fatal(err)
	}
	got, err := ParseServerPropertiesFile(file)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range props {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
	if got := ParseServerPropertiesString(`motd=\u00C9t\u00e9 \uD83D\uDE00`)["motd"]; got != "Été 😀" {
		t.Errorf("unicode: %q", got)
	}
}

func TestUpdatePropertiesKeepsOtherLines(t *testing.T) {
	file := path.Join(t.TempDir(), "server.properties")
	os.WriteFile(file, []byte("#comment\nb=1\nlevel-type=minecraft\\:normal\na=x=y\n"), 0644)
	if err := UpdateServerPropertiesFile(file, map[string]string{"b": "2", "new": "n"}); err != nil {
		t.Fatal(err)
	}
	content, _ := os.ReadFile(file)
	if want := "#comment\nb=2\nlevel-type=minecraft\\:normal\na=x=y\nnew=n\n"; string(content) != want {
		t.Errorf("got %q", content)
	}
}

func TestFolderName(t *testing.T) {
	for name, want := range map[string]string{"Mon été": "Mon_été", "../x": ".._x", "..": "", "  ": "", "a/b": "a_b"} {
		if got := FolderName(name); got != want {
			t.Errorf("%q: got %q, want %q", name, got, want)
		}
	}
}

func TestCreateServer(t *testing.T) {
	old := appDataPath
	t.Cleanup(func() { SetDataDir(old) })
	SetDataDir(t.TempDir())
	os.MkdirAll(VersionsPath, 0700)
	os.WriteFile(path.Join(VersionsPath, "v.jar"), []byte("jar"), 0644)

	create := func(name, jar string) error {
		return CreateServer(Config{}, Server{Path: path.Join(ServersPath, name), Version: jar,
			Properties: ParseServerPropertiesString(DefaultServerPropertiesContent)})
	}
	for _, name := range []string{"a", "b"} {
		if err := create(name, "v.jar"); err != nil {
			t.Fatal(err)
		}
	}
	if err := create("a", "v.jar"); err == nil || !strings.Contains(err.Error(), "déjà") {
		t.Errorf("duplicate: %v", err)
	}
	if err := create("c", "missing.jar"); err == nil {
		t.Error("expected an error for a missing jar")
	}
	servers := LoadServers(Config{})
	if len(servers) != 2 || servers[0].Port() != MinPort || servers[1].Port() != MinPort+1 || servers[1].Version != "v.jar" {
		t.Errorf("servers = %+v", servers)
	}
}
