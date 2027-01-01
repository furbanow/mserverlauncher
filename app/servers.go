package app

import (
	"encoding/json"
	"errors"
	"io"
	"io/ioutil"
	"os"
	"path"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

type Server struct {
	Id         int
	Path       string
	Version    string
	Properties map[string]string
	Fabric     string // version of the Fabric loader, "" for an official server
	Mods       []Mod
}

type ServerConfig struct {
	ServerJarFile string `json:"server_jar_file"`
	// Fabric is the version of the loader in fabric-server.jar, made for FabricGame.
	Fabric     string      `json:"fabric_loader,omitempty"`
	FabricGame string      `json:"fabric_game,omitempty"`
	Mods       []ModRecord `json:"mods,omitempty"`
}

func (s Server) SetPort(port int) {
	s.Properties["server-port"] = strconv.Itoa(port)
}

func (s Server) Port() int {
	v, err := strconv.Atoi(s.Properties["server-port"])
	if err != nil {
		return 0
	}

	return v
}

func (s Server) SetName(name string) {
	s.Properties["motd"] = name
}

func (s Server) Name() string {
	return s.Properties["motd"]
}

func (s Server) SetGameMode(mode string) {
	s.Properties["gamemode"] = mode
}

func (s Server) GameMode() string {
	return s.Properties["gamemode"]
}

func (s Server) SetDifficulty(diff string) {

	if diff == "hardcore" {
		s.Properties["difficulty"] = "hard"
		s.Properties["hardcore"] = "true"
		return
	}

	s.Properties["difficulty"] = diff
	s.Properties["hardcore"] = "false"

}

func (s Server) SetSeed(seed string) {
	s.Properties["level-seed"] = seed
}

func (s Server) Difficulty() string {

	if s.Properties["hardcore"] == "true" {
		return "hardcore"
	}

	return s.Properties["difficulty"]
}

// LoadServers returns the servers sorted by port. Folders without a readable
// server.properties are skipped.
func LoadServers(config Config) []*Server {
	var servers []*Server

	direntries, _ := os.ReadDir(ServersPath)
	for _, d := range direntries {
		if !d.IsDir() {
			continue
		}
		dir := path.Join(ServersPath, d.Name())
		props, err := ParseServerPropertiesFile(path.Join(dir, propertiesFile))
		if err != nil {
			continue
		}
		config := LoadServerConfig(path.Join(dir, serverConfigFile))
		servers = append(servers, &Server{
			Path:       dir,
			Version:    config.ServerJarFile,
			Properties: props,
			Fabric:     config.Fabric,
			Mods:       loadMods(dir, config.Mods),
		})
	}

	sort.SliceStable(servers, func(i, j int) bool {
		return servers[i].Port() < servers[j].Port()
	})
	for i, s := range servers {
		s.Id = i + 1
	}
	return servers
}

const (
	MinPort        = 55555
	propertiesFile = "server.properties"

	serverConfigFile = "mserverlauncher.json"
)

// FolderName turns the name of a server into a safe folder name ("" if nothing is left).
func FolderName(name string) string {
	name = strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("-_.'()!+", r) {
			return r
		}
		return '_'
	}, strings.TrimSpace(name))
	if strings.Trim(name, "._") == "" {
		return ""
	}
	return name
}

// CreateServer writes the folder of a new server, on the first free port.
func CreateServer(config Config, server Server) (err error) {
	servers := LoadServers(config)
	server.SetPort(MinPort)
	for i := range servers {
		if i == len(servers)-1 || servers[i+1].Port() > servers[i].Port()+1 {
			server.SetPort(servers[i].Port() + 1)
			break
		}
	}

	if err := os.MkdirAll(ServersPath, 0700); err != nil {
		return err
	}
	if err := os.Mkdir(server.Path, 0777); err != nil {
		if os.IsExist(err) {
			return errors.New("un serveur porte déjà ce nom")
		}
		return err
	}
	// The folder is new: nothing of value is lost by removing it.
	defer func() {
		if err != nil {
			os.RemoveAll(server.Path)
		}
	}()

	if err := SaveServerPropertiesFile(server.Properties, path.Join(server.Path, propertiesFile)); err != nil {
		return err
	}
	if err := os.WriteFile(path.Join(server.Path, "eula.txt"), []byte(Eula), 0644); err != nil {
		return err
	}
	return SetServerVersion(server, server.Version)
}

// DeleteServer removes the folder of a server, with its world. The copies of the
// world in the backups folder are kept.
func DeleteServer(server Server) error {
	// Never remove anything else than a folder of the servers folder.
	if path.Dir(server.Path) != path.Clean(ServersPath) {
		return errors.New("ce dossier n'est pas celui d'un serveur")
	}
	return os.RemoveAll(server.Path)
}

// HasBackups tells whether copies of the world exist.
func (s Server) HasBackups() bool {
	return len(listBackups(path.Join(BackupsPath, path.Base(s.Path)))) > 0
}

// SetServerVersion installs a jar of the versions folder in a server without mods
// (see PlanVersion for the others).
func SetServerVersion(server Server, jar string) error {
	if err := copyFile(path.Join(VersionsPath, jar), path.Join(server.Path, "server.jar")); err != nil {
		return err
	}
	config := LoadServerConfig(path.Join(server.Path, serverConfigFile))
	config.ServerJarFile = jar
	return saveServerConfig(server.Path, config)
}

// copyFile only replaces dst once the copy is complete.
func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	tmp := dst + ".part"
	defer os.Remove(tmp)
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

// UpdateProperties changes some properties of the server, in memory and on disk.
func (s Server) UpdateProperties(changes map[string]string) error {
	if err := UpdateServerPropertiesFile(path.Join(s.Path, propertiesFile), changes); err != nil {
		return err
	}
	for k, v := range changes {
		s.Properties[k] = v
	}
	return nil
}

// PropertiesPath is the path of the server.properties file.
func (s Server) PropertiesPath() string { return path.Join(s.Path, propertiesFile) }

func saveServerConfig(dir string, config ServerConfig) error {
	content, err := json.Marshal(config)
	if err != nil {
		return err
	}
	return writeLines(path.Join(dir, serverConfigFile), []string{string(content)})
}

func LoadServerConfig(serverConfigPath string) ServerConfig {

	var config ServerConfig
	bytes, err := ioutil.ReadFile(serverConfigPath)
	if err != nil {
		return config
	}

	err = json.Unmarshal(bytes, &config)
	if err != nil {
		return config
	}

	return config
}
