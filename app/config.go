package app

import (
	"encoding/json"
	"io/ioutil"
	"os"
	"os/user"
	"path"
)

const appFolderName = ".mserverlauncher"

var configFilePath string
var ServersPath string
var appDataPath string
var VersionsPath string
var BackupsPath string

func init() {
	usr, err := user.Current()
	if err != nil {
		return
	}
	SetDataDir(path.Join(usr.HomeDir, appFolderName))
}

// SetDataDir changes the folder holding the servers and the versions.
func SetDataDir(dir string) {
	appDataPath = dir
	configFilePath = path.Join(appDataPath, "config.json")
	ServersPath = path.Join(appDataPath, "servers")
	VersionsPath = path.Join(appDataPath, "versions")
	BackupsPath = path.Join(appDataPath, "backups")
}

type Config struct {
}

func LoadConfig() (Config, error) {

	_, err := os.Stat(configFilePath)
	if os.IsNotExist(err) {
		return CreateConfig()
	}

	var config Config
	buf, err := os.ReadFile(configFilePath)
	if err != nil {

		return Config{}, err
	}
	err = json.Unmarshal(buf, &config)
	if err != nil {
		return Config{}, err
	}
	return config, nil
}

func CreateConfig() (Config, error) {

	c := Config{}

	buf, _ := json.MarshalIndent(c, "", "\t")

	for _, dir := range []string{appDataPath, ServersPath, VersionsPath} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return c, err
		}
	}

	return c, ioutil.WriteFile(configFilePath, buf, 0644)
}
