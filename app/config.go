package app

import (
	"encoding/json"
	"fmt"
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

func init() {
	usr, _ := user.Current()
	usrDir := usr.HomeDir
	appDataPath = path.Join(usrDir, appFolderName)
	configFilePath = path.Join(appDataPath, "config.json")
	ServersPath = path.Join(appDataPath, "servers")
	VersionsPath = path.Join(appDataPath, "versions")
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

	fmt.Printf("Creating config file at %s\n", appDataPath)
	c := Config{}

	buf, _ := json.MarshalIndent(c, "", "\t")

	if dirExists(appDataPath) {
		if err := os.MkdirAll(appDataPath, 0700); err != nil {
			return c, err
		}
	}

	if !dirExists(ServersPath) {
		if err := os.Mkdir(ServersPath, 0700); err != nil {
			return c, err
		}
	}

	if !dirExists(ServersPath) {
		if err := os.Mkdir(VersionsPath, 0700); err != nil {
			return c, err
		}
	}

	return c, ioutil.WriteFile(configFilePath, buf, 0644)
}

func dirExists(path string) bool {
	_, err := os.Stat(path)
	return os.IsNotExist(err)
}
