package app

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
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

	tmp, err := os.CreateTemp(VersionsPath, "download-*.part")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()

	hash := sha1.New()
	counter := &progressWriter{total: v.Downloads.Server.Size, report: progress}
	if err := fetch(ctx, downloadClient, v.Downloads.Server.Url, io.MultiWriter(tmp, hash, counter)); err != nil {
		return "", err
	}
	if hex.EncodeToString(hash.Sum(nil)) != v.Downloads.Server.Sha1 {
		return "", errCorrupted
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

var errCorrupted = errors.New("le fichier téléchargé est abîmé, réessaie")

// Some sites refuse clients without a name. It must not tell anything about the user.
const userAgent = "minecraft-server-launcher"

// statusError is an answer of a site other than "200 OK".
type statusError struct {
	code         int
	host, status string
}

func (e *statusError) Error() string {
	return fmt.Sprintf("réponse inattendue de %s : %s", e.host, e.status)
}

// notFound tells that the site answered, but does not have what was asked.
func notFound(err error) bool {
	var status *statusError
	return errors.As(err, &status) && (status.code == http.StatusNotFound || status.code == http.StatusBadRequest)
}

// fetch writes the content of a URL to w.
func fetch(ctx context.Context, client *http.Client, url string, w io.Writer) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return &statusError{resp.StatusCode, req.URL.Host, resp.Status}
	}
	_, err = io.Copy(w, resp.Body)
	return err
}

func getJSON(url string, dest interface{}) error {
	return getJSONContext(context.Background(), url, dest)
}

func getJSONContext(ctx context.Context, url string, dest interface{}) error {
	var buf bytes.Buffer
	if err := fetch(ctx, metaClient, url, &buf); err != nil {
		return err
	}
	return json.Unmarshal(buf.Bytes(), dest)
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
