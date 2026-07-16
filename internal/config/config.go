package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

const Version = 1

type Config struct {
	Version      int          `yaml:"version"`
	Installation Installation `yaml:"installation"`
	Paths        Paths        `yaml:"paths"`
	Services     Services     `yaml:"services"`
	Network      Network      `yaml:"network"`
}

type Installation struct {
	Name     string `yaml:"name"`
	Root     string `yaml:"root"`
	Timezone string `yaml:"timezone"`
	PUID     int    `yaml:"puid"`
	PGID     int    `yaml:"pgid"`
}

type Paths struct {
	Data       string `yaml:"data"`
	Downloads  string `yaml:"downloads"`
	Incomplete string `yaml:"incomplete"`
	Movies     string `yaml:"movies"`
	Television string `yaml:"television"`
	Backups    string `yaml:"backups"`
}

type Services struct {
	Sonarr      Service `yaml:"sonarr"`
	Radarr      Service `yaml:"radarr"`
	Prowlarr    Service `yaml:"prowlarr"`
	QBittorrent Service `yaml:"qbittorrent"`
}

type Service struct {
	Enabled bool   `yaml:"enabled"`
	Port    int    `yaml:"port"`
	Image   string `yaml:"image,omitempty"`
}

type Network struct {
	Exposure string `yaml:"exposure"`
}

func Default() Config {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	root := filepath.Join(home, "arrpilot")
	data := filepath.Join(root, "data")
	return Config{
		Version:      Version,
		Installation: Installation{Name: "home-media", Root: root, Timezone: "UTC", PUID: currentID(), PGID: currentID()},
		Paths:        Paths{Data: data, Downloads: filepath.Join(data, "torrents"), Incomplete: filepath.Join(data, "torrents", "incomplete"), Movies: filepath.Join(data, "media", "movies"), Television: filepath.Join(data, "media", "tv"), Backups: filepath.Join(data, "backups")},
		Services:     Services{Sonarr: Service{Enabled: true, Port: 8989, Image: "lscr.io/linuxserver/sonarr:latest"}, Radarr: Service{Enabled: true, Port: 7878, Image: "lscr.io/linuxserver/radarr:latest"}, Prowlarr: Service{Enabled: true, Port: 9696, Image: "lscr.io/linuxserver/prowlarr:latest"}, QBittorrent: Service{Enabled: true, Port: 8080, Image: "lscr.io/linuxserver/qbittorrent:latest"}},
		Network:      Network{Exposure: "lan"},
	}
}

func Load(path string) (Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}
	var c Config
	if err := yaml.Unmarshal(b, &c); err != nil {
		return Config{}, fmt.Errorf("parse config: %w", err)
	}
	return c, nil
}

func Save(path string, c Config) error {
	b, err := yaml.Marshal(c)
	if err != nil {
		return fmt.Errorf("encode config: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0750); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0600); err != nil {
		return fmt.Errorf("write config: %w", err)
	}
	return os.Rename(tmp, path)
}

func (c Config) Validate() error {
	var problems []string
	if c.Version != Version {
		problems = append(problems, fmt.Sprintf("version: expected %d", Version))
	}
	if strings.TrimSpace(c.Installation.Name) == "" {
		problems = append(problems, "installation.name: required")
	}
	if c.Installation.Root == "" {
		problems = append(problems, "installation.root: required")
	}
	if c.Paths.Data == "" {
		problems = append(problems, "paths.data: required")
	}
	for label, p := range map[string]string{"paths.downloads": c.Paths.Downloads, "paths.incomplete": c.Paths.Incomplete, "paths.movies": c.Paths.Movies, "paths.television": c.Paths.Television, "paths.backups": c.Paths.Backups} {
		if p == "" {
			problems = append(problems, label+": required")
		}
	}
	if c.Network.Exposure != "lan" && c.Network.Exposure != "localhost" {
		problems = append(problems, "network.exposure: must be lan or localhost")
	}
	ports := map[int]string{}
	for _, x := range []struct {
		name string
		s    Service
	}{{"services.sonarr", c.Services.Sonarr}, {"services.radarr", c.Services.Radarr}, {"services.prowlarr", c.Services.Prowlarr}, {"services.qbittorrent", c.Services.QBittorrent}} {
		if !x.s.Enabled {
			continue
		}
		if x.s.Port < 1 || x.s.Port > 65535 {
			problems = append(problems, x.name+".port: must be between 1 and 65535")
			continue
		}
		if prior, ok := ports[x.s.Port]; ok {
			problems = append(problems, fmt.Sprintf("%s.port: conflicts with %s", x.name, prior))
		}
		ports[x.s.Port] = x.name
	}
	for a, b := range map[string]string{"paths.movies": c.Paths.Movies, "paths.television": c.Paths.Television} {
		if overlaps(c.Paths.Downloads, b) {
			problems = append(problems, a+": must not overlap paths.downloads")
		}
	}
	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "; "))
	}
	return nil
}

func overlaps(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	return a == b || strings.HasPrefix(a, b+string(os.PathSeparator)) || strings.HasPrefix(b, a+string(os.PathSeparator))
}
func currentID() int { return 1000 } // Windows has no POSIX uid; Linux deployments may override this in config.
