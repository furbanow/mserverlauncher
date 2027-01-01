package app

import (
	"archive/zip"
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
)

// Fabric is the program which adds mods to the official server. Its launcher
// (fabric-server.jar) sits next to server.jar, which stays the official one.

// FabricURL is a variable so that tests can replace it.
var FabricURL = "https://meta.fabricmc.net/v2"

const fabricJar = "fabric-server.jar"

// readZipFile returns the content of a small file of a jar.
func readZipFile(jar, name string) ([]byte, error) {
	z, err := zip.OpenReader(jar)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	f, err := z.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, 1<<20))
}

// gameVersion reads the version of Minecraft written inside an official server jar.
func gameVersion(jar string) (string, error) {
	var v struct {
		Id string `json:"id"`
	}
	content, err := readZipFile(jar, "version.json")
	if err == nil {
		err = json.Unmarshal(content, &v)
	}
	if err != nil || v.Id == "" {
		return "", errors.New("les mods ne marchent pas avec cette version de Minecraft (il faut la 1.14 ou plus récente)")
	}
	return v.Id, nil
}

// GameVersion is the version of Minecraft the server runs.
func (s Server) GameVersion() (string, error) {
	return gameVersion(path.Join(s.Path, "server.jar"))
}

type fabricVersion struct {
	Version string `json:"version"`
	Stable  bool   `json:"stable"`
}

// latestStable returns the first stable version, or the first one.
func latestStable(versions []fabricVersion) string {
	for _, v := range versions {
		if v.Stable {
			return v.Version
		}
	}
	if len(versions) > 0 {
		return versions[0].Version
	}
	return ""
}

// findFabric returns the newest loader for a version of Minecraft and the URL of its launcher.
func findFabric(ctx context.Context, game string) (loader, launcherURL string, err error) {
	var found []struct {
		Loader fabricVersion `json:"loader"`
	}
	base := FabricURL + "/versions/loader/" + url.PathEscape(game)
	if err := getJSONContext(ctx, base, &found); err != nil && !notFound(err) {
		return "", "", err
	}
	var loaders, installers []fabricVersion
	for _, f := range found {
		loaders = append(loaders, f.Loader)
	}
	if loader = latestStable(loaders); loader == "" {
		return "", "", fmt.Errorf("les mods ne sont pas encore disponibles pour Minecraft %s", game)
	}
	if err := getJSONContext(ctx, FabricURL+"/versions/installer", &installers); err != nil {
		return "", "", err
	}
	installer := latestStable(installers)
	if installer == "" {
		return "", "", errors.New("Fabric est introuvable")
	}
	return loader, base + "/" + url.PathEscape(loader) + "/" + url.PathEscape(installer) + "/server/jar", nil
}

// downloadFabric saves the launcher. The site gives no checksum: its content is checked instead.
func downloadFabric(ctx context.Context, launcherURL, game, dst string) error {
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	w := bufio.NewWriter(out)
	err = errors.Join(fetch(ctx, downloadClient, launcherURL, w), w.Flush(), out.Close())
	if err != nil {
		return err
	}
	content, err := readZipFile(dst, "install.properties")
	if err != nil || ParseServerPropertiesString(string(content))["game-version"] != game {
		return errCorrupted
	}
	return nil
}
