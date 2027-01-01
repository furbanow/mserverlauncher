package app

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"regexp"
	"strconv"
	"time"
)

// JavaPath is a variable so that tests can replace it.
var JavaPath = "/usr/bin/java"

// manifestURL is Mojang's official list of versions. It is a variable so that tests can replace it.
var manifestURL = "https://piston-meta.mojang.com/mc/game/version_manifest_v2.json"

var metaClient = &http.Client{Timeout: 10 * time.Second}
var downloadClient = &http.Client{Timeout: 30 * time.Minute}

// Manifest lists the official versions, newest first.
type Manifest struct {
	Latest struct {
		Release string `json:"release"`
	} `json:"latest"`
	Versions []ManifestVersion `json:"versions"`
}

type ManifestVersion struct {
	Id   string `json:"id"`
	Type string `json:"type"`
	Url  string `json:"url"`
}

// OfficialVersion describes the server jar of one official version.
type OfficialVersion struct {
	Id        string `json:"id"`
	Downloads struct {
		Server struct {
			Sha1 string `json:"sha1"`
			Size int64  `json:"size"`
			Url  string `json:"url"`
		} `json:"server"`
	} `json:"downloads"`
	JavaVersion struct {
		Major int `json:"majorVersion"`
	} `json:"javaVersion"`
}

func FetchManifest() (*Manifest, error) {
	var m Manifest
	if err := getJSON(manifestURL, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

// Releases returns the ids of the newest stable versions, at most max.
func (m *Manifest) Releases(max int) []string {
	var ids []string
	for _, v := range m.Versions {
		if len(ids) == max {
			break
		}
		if v.Type == "release" {
			ids = append(ids, v.Id)
		}
	}
	return ids
}

func (m *Manifest) FetchVersion(id string) (*OfficialVersion, error) {
	for _, v := range m.Versions {
		if v.Id != id {
			continue
		}
		var version OfficialVersion
		if err := getJSON(v.Url, &version); err != nil {
			return nil, err
		}
		if version.Downloads.Server.Url == "" {
			return nil, fmt.Errorf("la version %s n'a pas de serveur officiel", id)
		}
		return &version, nil
	}
	return nil, fmt.Errorf("la version %s n'existe pas", id)
}

// VersionFileName is the name given to a downloaded jar in the versions folder.
func VersionFileName(id string) string {
	return "server_" + id + ".jar"
}

func IsVersionInstalled(id string) bool {
	_, err := os.Stat(path.Join(VersionsPath, VersionFileName(id)))
	return err == nil
}

// DownloadVersion saves the server jar in the versions folder and returns its file name.
// The jar only gets its final name once complete and verified.
func DownloadVersion(ctx context.Context, v *OfficialVersion, progress func(done, total int64)) (string, error) {
	if err := os.MkdirAll(VersionsPath, 0700); err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.Downloads.Server.Url, nil)
	if err != nil {
		return "", err
	}
	resp, err := downloadClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("réponse inattendue du site de Minecraft : %s", resp.Status)
	}

	tmp, err := os.CreateTemp(VersionsPath, "download-*.part")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()

	hash := sha1.New()
	counter := &progressWriter{total: v.Downloads.Server.Size, report: progress}
	if _, err := io.Copy(io.MultiWriter(tmp, hash, counter), resp.Body); err != nil {
		return "", err
	}
	if hex.EncodeToString(hash.Sum(nil)) != v.Downloads.Server.Sha1 {
		return "", fmt.Errorf("le fichier téléchargé est abîmé, réessaie")
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}

	name := VersionFileName(v.Id)
	return name, os.Rename(tmp.Name(), path.Join(VersionsPath, name))
}

// InstalledJavaVersion returns the major version of Java, or 0 if it is unknown.
func InstalledJavaVersion() int {
	out, err := exec.Command(JavaPath, "-version").CombinedOutput()
	if err != nil {
		return 0
	}
	return parseJavaVersion(string(out))
}

// Before Java 9, versions were written "1.8.0".
var javaVersionRegexp = regexp.MustCompile(`version "(?:1\.)?(\d+)`)

func parseJavaVersion(output string) int {
	match := javaVersionRegexp.FindStringSubmatch(output)
	if match == nil {
		return 0
	}
	major, _ := strconv.Atoi(match[1])
	return major
}

func getJSON(url string, dest interface{}) error {
	resp, err := metaClient.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("réponse inattendue du site de Minecraft : %s", resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(dest)
}

type progressWriter struct {
	done, total int64
	report      func(done, total int64)
}

func (p *progressWriter) Write(b []byte) (int, error) {
	p.done += int64(len(b))
	if p.report != nil {
		p.report(p.done, p.total)
	}
	return len(b), nil
}
