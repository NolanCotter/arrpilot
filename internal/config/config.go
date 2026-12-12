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

// QualityPresets are the named quality profiles understood by the quality
// wizard. "custom" keeps whatever profiles the user edits by hand.
var QualityPresets = []string{"balanced", "web-1080p", "remux-2160p", "uhd-mixed", "custom"}

type Config struct {
	Version      int          `yaml:"version"`
	Installation Installation `yaml:"installation"`
	Paths        Paths        `yaml:"paths"`
	Services     Services     `yaml:"services"`
	Network      Network      `yaml:"network"`
	Quality      Quality      `yaml:"quality"`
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
	Music      string `yaml:"music"`
	Backups    string `yaml:"backups"`
}

type Services struct {
	Sonarr      Service `yaml:"sonarr"`
	Radarr      Service `yaml:"radarr"`
	Prowlarr    Service `yaml:"prowlarr"`
	QBittorrent Service `yaml:"qbittorrent"`
	Jellyfin    Service `yaml:"jellyfin"`
	Seerr       Service `yaml:"seerr"`
	Bazarr      Service `yaml:"bazarr"`
	Lidarr      Service `yaml:"lidarr"`
	SABnzbd     Service `yaml:"sabnzbd"`
	Plex        Service `yaml:"plex"`
	Emby        Service `yaml:"emby"`
	Requestrr   Service `yaml:"requestrr"`
	Configarr   Service `yaml:"configarr"`
	Gluetun     Service `yaml:"gluetun"`
	Caddy       Service `yaml:"caddy"`
	Homarr      Service `yaml:"homarr"`
}

type Service struct {
	Enabled bool   `yaml:"enabled"`
	Port    int    `yaml:"port"`
	Image   string `yaml:"image,omitempty"`
}

// NamedService pairs a catalog identifier with its user-facing settings.
type NamedService struct {
	ID          string
	DisplayName string
	Service     Service
}

// List returns every supported service in canonical order.
func (s Services) List() []NamedService {
	return []NamedService{
		{"sonarr", "Sonarr", s.Sonarr},
		{"radarr", "Radarr", s.Radarr},
		{"prowlarr", "Prowlarr", s.Prowlarr},
		{"qbittorrent", "qBittorrent", s.QBittorrent},
		{"jellyfin", "Jellyfin", s.Jellyfin},
		{"seerr", "Seerr", s.Seerr},
		{"bazarr", "Bazarr", s.Bazarr},
		{"lidarr", "Lidarr", s.Lidarr},
		{"sabnzbd", "SABnzbd", s.SABnzbd},
		{"plex", "Plex", s.Plex},
		{"emby", "Emby", s.Emby},
		{"requestrr", "Requestrr", s.Requestrr},
		{"configarr", "Configarr", s.Configarr},
		{"gluetun", "Gluetun", s.Gluetun},
		{"caddy", "Caddy", s.Caddy},
		{"homarr", "Homarr", s.Homarr},
	}
}

// EnabledServices returns the subset of the catalog that is switched on.
func (c Config) EnabledServices() []NamedService {
	var out []NamedService
	for _, s := range c.Services.List() {
		if s.Service.Enabled {
			out = append(out, s)
		}
	}
	return out
}

// ServiceByID returns the service settings for a catalog identifier.
func (c Config) ServiceByID(id string) (NamedService, bool) {
	for _, s := range c.Services.List() {
		if s.ID == id {
			return s, true
		}
	}
	return NamedService{}, false
}

type Network struct {
	Exposure string `yaml:"exposure"`
}

// Quality holds the quality-profile preset and the optional Recyclarr sync.
type Quality struct {
	Preset    string          `yaml:"preset"`
	Recyclarr RecyclarrConfig `yaml:"recyclarr"`
}

// RecyclarrConfig toggles the Recyclarr tool service and its sync schedule.
// Recyclarr itself is run on demand (`arrpilot recyclarr`); the schedule is
// recorded in the generated configuration for use by an external scheduler.
type RecyclarrConfig struct {
	Enabled  bool   `yaml:"enabled"`
	Schedule string `yaml:"schedule,omitempty"`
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
		Paths:        Paths{Data: data, Downloads: filepath.Join(data, "torrents"), Incomplete: filepath.Join(data, "torrents", "incomplete"), Movies: filepath.Join(data, "media", "movies"), Television: filepath.Join(data, "media", "tv"), Music: filepath.Join(data, "media", "music"), Backups: filepath.Join(data, "backups")},
		Services: Services{
			Sonarr:      Service{Enabled: true, Port: 8989, Image: "lscr.io/linuxserver/sonarr:latest"},
			Radarr:      Service{Enabled: true, Port: 7878, Image: "lscr.io/linuxserver/radarr:latest"},
			Prowlarr:    Service{Enabled: true, Port: 9696, Image: "lscr.io/linuxserver/prowlarr:latest"},
			QBittorrent: Service{Enabled: true, Port: 8080, Image: "lscr.io/linuxserver/qbittorrent:latest"},
			Jellyfin:    Service{Port: 8096, Image: "lscr.io/linuxserver/jellyfin:latest"},
			Seerr:       Service{Port: 5055, Image: "ghcr.io/seerr-team/seerr:latest"},
			Bazarr:      Service{Port: 6767, Image: "lscr.io/linuxserver/bazarr:latest"},
			Lidarr:      Service{Port: 8686, Image: "lscr.io/linuxserver/lidarr:latest"},
			SABnzbd:     Service{Port: 8081, Image: "lscr.io/linuxserver/sabnzbd:latest"},
			Plex:        Service{Port: 32400, Image: "lscr.io/linuxserver/plex:latest"},
			Emby:        Service{Port: 8097, Image: "lscr.io/linuxserver/emby:latest"},
			Requestrr:   Service{Port: 4545, Image: "lscr.io/linuxserver/requestrr:latest"},
			Configarr:   Service{Port: 3100, Image: "ghcr.io/raydak-labs/configarr:latest"},
			Gluetun:     Service{Port: 8888, Image: "qmcgaw/gluetun:latest"},
			Caddy:       Service{Port: 80, Image: "caddy:latest"},
			Homarr:      Service{Port: 7575, Image: "ghcr.io/homarr-labs/homarr:latest"},
		},
		Network: Network{Exposure: "lan"},
		Quality: Quality{Preset: "balanced"},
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
	if c.Quality.Preset == "" {
		c.Quality.Preset = "balanced"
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
	if c.Services.Lidarr.Enabled && c.Paths.Music == "" {
		problems = append(problems, "paths.music: required when services.lidarr is enabled")
	}
	if c.Network.Exposure != "lan" && c.Network.Exposure != "localhost" {
		problems = append(problems, "network.exposure: must be lan or localhost")
	}
	preset := c.Quality.Preset
	if preset == "" {
		preset = "balanced"
	}
	known := false
	for _, p := range QualityPresets {
		if preset == p {
			known = true
		}
	}
	if !known {
		problems = append(problems, fmt.Sprintf("quality.preset: unknown preset %q (want one of %s)", preset, strings.Join(QualityPresets, ", ")))
	}
	if c.Quality.Recyclarr.Enabled && strings.TrimSpace(c.Quality.Recyclarr.Schedule) == "" {
		problems = append(problems, "quality.recyclarr.schedule: required when recyclarr is enabled")
	}
	ports := map[int]string{}
	for _, x := range c.Services.List() {
		if !x.Service.Enabled {
			continue
		}
		label := "services." + x.ID
		if x.Service.Port < 1 || x.Service.Port > 65535 {
			problems = append(problems, label+".port: must be between 1 and 65535")
			continue
		}
		if prior, ok := ports[x.Service.Port]; ok {
			problems = append(problems, fmt.Sprintf("%s.port: conflicts with %s", label, prior))
		}
		ports[x.Service.Port] = label
	}
	for a, b := range map[string]string{"paths.movies": c.Paths.Movies, "paths.television": c.Paths.Television, "paths.music": c.Paths.Music} {
		if b != "" && overlaps(c.Paths.Downloads, b) {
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
