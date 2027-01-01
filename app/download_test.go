package app

import (
	"context"
	"crypto/sha1"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"reflect"
	"testing"
)

func setupFakeMojang(t *testing.T, sha string) {
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	mux.HandleFunc("/manifest", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"latest":{"release":"2.0"},"versions":[
			{"id":"2.1-snap","type":"snapshot","url":"%[1]s/v"},
			{"id":"2.0","type":"release","url":"%[1]s/v"},
			{"id":"1.9","type":"release","url":"%[1]s/noserver"}]}`, srv.URL)
	})
	mux.HandleFunc("/v", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"id":"2.0","downloads":{"server":{"sha1":"%s","size":3,"url":"%s/jar"}},"javaVersion":{"majorVersion":25}}`, sha, srv.URL)
	})
	mux.HandleFunc("/noserver", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"id":"1.9","downloads":{}}`)
	})
	mux.HandleFunc("/jar", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "jar") })

	oldURL, oldPath := manifestURL, VersionsPath
	manifestURL, VersionsPath = srv.URL+"/manifest", path.Join(t.TempDir(), "versions")
	t.Cleanup(func() {
		srv.Close()
		manifestURL, VersionsPath = oldURL, oldPath
	})
}

func TestDownloadVersion(t *testing.T) {
	setupFakeMojang(t, fmt.Sprintf("%x", sha1.Sum([]byte("jar"))))

	m, err := FetchManifest()
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Releases(10); !reflect.DeepEqual(got, []string{"2.0", "1.9"}) {
		t.Errorf("Releases = %v", got)
	}
	if _, err := m.FetchVersion("1.9"); err == nil {
		t.Error("expected an error for a version without server")
	}
	if _, err := m.FetchVersion("nope"); err == nil {
		t.Error("expected an error for an unknown version")
	}

	v, err := m.FetchVersion(m.Latest.Release)
	if err != nil {
		t.Fatal(err)
	}
	if v.JavaVersion.Major != 25 {
		t.Errorf("java = %d", v.JavaVersion.Major)
	}
	name, err := DownloadVersion(context.Background(), v, nil)
	if err != nil {
		t.Fatal(err)
	}
	content, _ := os.ReadFile(path.Join(VersionsPath, name))
	if name != "server_2.0.jar" || string(content) != "jar" || !IsVersionInstalled("2.0") {
		t.Errorf("name = %q, content = %q", name, content)
	}
}

func TestDownloadVersionCorrupted(t *testing.T) {
	setupFakeMojang(t, "bad")
	m, err := FetchManifest()
	if err != nil {
		t.Fatal(err)
	}
	v, err := m.FetchVersion("2.0")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DownloadVersion(context.Background(), v, nil); err == nil {
		t.Error("expected a checksum error")
	}
	if files, _ := os.ReadDir(VersionsPath); len(files) != 0 {
		t.Errorf("files left behind: %v", files)
	}
}

func TestParseJavaVersion(t *testing.T) {
	for out, want := range map[string]int{
		`openjdk version "21.0.13.1" 2026-11-17`: 21,
		`java version "1.8.0_292"`:               8,
		`openjdk version "25" 2025-09-16`:        25,
		`garbage`:                                0,
	} {
		if got := parseJavaVersion(out); got != want {
			t.Errorf("%q: got %d, want %d", out, got, want)
		}
	}
}
