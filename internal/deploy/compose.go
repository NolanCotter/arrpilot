package deploy

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/NolanCotter/arrpilot/internal/config"
	"github.com/NolanCotter/arrpilot/internal/quality"
	"gopkg.in/yaml.v3"
)

type Compose struct {
	Name     string             `yaml:"name"`
	Services map[string]Service `yaml:"services"`
	Networks map[string]Network `yaml:"networks"`
}
type Service struct {
	Image         string            `yaml:"image"`
	ContainerName string            `yaml:"container_name"`
	Environment   []string          `yaml:"environment"`
	Volumes       []string          `yaml:"volumes"`
	Ports         []string          `yaml:"ports"`
	Restart       string            `yaml:"restart"`
	Networks      []string          `yaml:"networks"`
	NetworkMode   string            `yaml:"network_mode,omitempty"`
	Profiles      []string          `yaml:"profiles,omitempty"`
	Capabilities  []string          `yaml:"capabilities,omitempty"`
	Devices       []string          `yaml:"devices,omitempty"`
	Labels        map[string]string `yaml:"labels"`
	SecurityOpt   []string          `yaml:"security_opt"`
	Healthcheck   *Healthcheck      `yaml:"healthcheck,omitempty"`
}
type Network struct {
	Name string `yaml:"name"`
}
type Healthcheck struct {
	Test     []string `yaml:"test"`
	Interval string   `yaml:"interval"`
	Timeout  string   `yaml:"timeout"`
	Retries  int      `yaml:"retries"`
}

// definition describes how one catalog service is rendered into Compose.
// internalPort is the port the container itself listens on; the host port
// always comes from the user configuration.
type definition struct {
	id           string
	internalPort int
	configPath   string // container path of the persistent config directory
	dataMount    bool
	extraEnv     []string
	extraVolumes []string
	devices      []string
}

var definitions = map[string]definition{
	"sonarr":      {id: "sonarr", internalPort: 8989, configPath: "/config", dataMount: true},
	"radarr":      {id: "radarr", internalPort: 7878, configPath: "/config", dataMount: true},
	"prowlarr":    {id: "prowlarr", internalPort: 9696, configPath: "/config", dataMount: true},
	"qbittorrent": {id: "qbittorrent", internalPort: 8080, configPath: "/config", dataMount: true, extraEnv: []string{"WEBUI_PORT=8080", "TORRENTING_PORT=6881"}},
	"jellyfin":    {id: "jellyfin", internalPort: 8096, configPath: "/config", dataMount: true},
	"seerr":       {id: "seerr", internalPort: 5055, configPath: "/app/config"},
	"bazarr":      {id: "bazarr", internalPort: 6767, configPath: "/config", dataMount: true},
	"lidarr":      {id: "lidarr", internalPort: 8686, configPath: "/config", dataMount: true},
	"sabnzbd":     {id: "sabnzbd", internalPort: 8080, configPath: "/config", dataMount: true},
	"plex":        {id: "plex", internalPort: 32400, configPath: "/config", dataMount: true, extraEnv: []string{"VERSION=docker"}, devices: []string{"/dev/dri:/dev/dri"}},
	"emby":        {id: "emby", internalPort: 8096, configPath: "/config", dataMount: true},
	"requestrr":   {id: "requestrr", internalPort: 4545, configPath: "/config"},
	"configarr":   {id: "configarr", internalPort: 3100, configPath: "/config"},
	"homarr":      {id: "homarr", internalPort: 7575, configPath: "/app/data"},
}

// Definition returns the Compose definition for a catalog service.
func Definition(id string) (definition, bool) {
	d, ok := definitions[id]
	return d, ok
}

// InternalPort returns the container-side port for a service, falling back
// to the configured host port for services without a catalog entry.
func InternalPort(id string, spec config.Service) int { return internalPort(id, spec) }

// internalPort returns the container-side port for a service, falling back to
// the configured host port for services without a catalog entry.
func internalPort(id string, spec config.Service) int {
	if d, ok := definitions[id]; ok {
		return d.internalPort
	}
	return spec.Port
}

// routedThroughGluetun reports whether a download client shares the Gluetun
// network namespace (and therefore publishes no ports of its own).
func routedThroughGluetun(c config.Config, id string) bool {
	if !c.Services.Gluetun.Enabled {
		return false
	}
	return id == "qbittorrent" || id == "sabnzbd"
}

func Generate(c config.Config) ([]byte, error) { return yaml.Marshal(Build(c)) }

func Build(c config.Config) Compose {
	network := c.Installation.Name + "-network"
	compose := Compose{Name: c.Installation.Name, Services: map[string]Service{}, Networks: map[string]Network{"arrpilot": {Name: network}}}
	for _, named := range c.EnabledServices() {
		switch named.ID {
		case "gluetun":
			compose.Services["gluetun"] = gluetunService(c, named.Service)
		case "caddy":
			compose.Services["caddy"] = caddyService(c, named.Service)
		default:
			compose.Services[named.ID] = standardService(c, named)
		}
	}
	if c.Quality.Recyclarr.Enabled {
		compose.Services["recyclarr"] = recyclarrService(c)
	}
	return compose
}

func standardService(c config.Config, named config.NamedService) Service {
	def, _ := definitions[named.ID]
	if routedThroughGluetun(c, named.ID) {
		s := baseService(c, named, def)
		s.NetworkMode = "service:gluetun"
		s.Ports = nil
		s.Networks = nil
		return s
	}
	s := baseService(c, named, def)
	switch named.ID {
	case "qbittorrent":
		s.Ports = append(s.Ports, "6881:6881", "6881:6881/udp")
	}
	return s
}

func baseService(c config.Config, named config.NamedService, def definition) Service {
	host := "127.0.0.1"
	if c.Network.Exposure == "lan" {
		host = "0.0.0.0"
	}
	env := []string{fmt.Sprintf("PUID=%d", c.Installation.PUID), fmt.Sprintf("PGID=%d", c.Installation.PGID), "TZ=" + c.Installation.Timezone}
	env = append(env, def.extraEnv...)
	sort.Strings(env)
	volumes := []string{filepath.Join(c.Installation.Root, "config", named.ID) + ":" + def.configPath}
	volumes = append(volumes, def.extraVolumes...)
	if def.dataMount {
		volumes = append(volumes, c.Paths.Data+":/data")
	}
	ports := []string{fmt.Sprintf("%s:%d:%d", host, named.Service.Port, def.internalPort)}
	return Service{
		Image:         image(named.Service, named.ID),
		ContainerName: c.Installation.Name + "-" + named.ID,
		Environment:   env,
		Volumes:       volumes,
		Ports:         ports,
		Restart:       "unless-stopped",
		Networks:      []string{"arrpilot"},
		Devices:       def.devices,
		Labels:        map[string]string{"io.arrpilot.managed": "true", "io.arrpilot.service": named.ID},
		SecurityOpt:   []string{"no-new-privileges:true"},
	}
}

func gluetunService(c config.Config, spec config.Service) Service {
	host := "127.0.0.1"
	if c.Network.Exposure == "lan" {
		host = "0.0.0.0"
	}
	ports := []string{fmt.Sprintf("%s:%d:8888", host, spec.Port)}
	// Download clients sharing this namespace publish their ports here.
	if c.Services.QBittorrent.Enabled {
		ports = append(ports, fmt.Sprintf("%s:%d:8080", host, c.Services.QBittorrent.Port), "6881:6881", "6881:6881/udp")
	}
	if c.Services.SABnzbd.Enabled {
		ports = append(ports, fmt.Sprintf("%s:%d:8080", host, c.Services.SABnzbd.Port))
	}
	env := []string{
		"TZ=" + c.Installation.Timezone,
		"VPN_SERVICE_PROVIDER=${ARRPILOT_VPN_SERVICE_PROVIDER:-custom}",
	}
	sort.Strings(env)
	return Service{
		Image:         image(spec, "gluetun"),
		ContainerName: c.Installation.Name + "-gluetun",
		Environment:   env,
		Ports:         ports,
		Restart:       "unless-stopped",
		Networks:      []string{"arrpilot"},
		Capabilities:  []string{"NET_ADMIN"},
		Devices:       []string{"/dev/net/tun:/dev/net/tun"},
		Labels:        map[string]string{"io.arrpilot.managed": "true", "io.arrpilot.service": "gluetun"},
		SecurityOpt:   []string{"no-new-privileges:true"},
	}
}

func caddyService(c config.Config, spec config.Service) Service {
	host := "127.0.0.1"
	if c.Network.Exposure == "lan" {
		host = "0.0.0.0"
	}
	env := []string{
		"TZ=" + c.Installation.Timezone,
		"XDG_CONFIG_HOME=/config",
		"XDG_DATA_HOME=/caddy-data",
	}
	sort.Strings(env)
	return Service{
		Image:         image(spec, "caddy"),
		ContainerName: c.Installation.Name + "-caddy",
		Environment:   env,
		Volumes: []string{
			filepath.Join(c.Installation.Root, "config", "caddy") + ":/config",
			filepath.Join(c.Installation.Root, "caddy", "data") + ":/caddy-data",
		},
		Ports:       []string{fmt.Sprintf("%s:%d:80", host, spec.Port), fmt.Sprintf("%s:443:443", host)},
		Restart:     "unless-stopped",
		Networks:    []string{"arrpilot"},
		Labels:      map[string]string{"io.arrpilot.managed": "true", "io.arrpilot.service": "caddy"},
		SecurityOpt: []string{"no-new-privileges:true"},
	}
}

func recyclarrService(c config.Config) Service {
	env := []string{fmt.Sprintf("PUID=%d", c.Installation.PUID), fmt.Sprintf("PGID=%d", c.Installation.PGID), "TZ=" + c.Installation.Timezone}
	sort.Strings(env)
	return Service{
		Image:         "ghcr.io/recyclarr/recyclarr:latest",
		ContainerName: c.Installation.Name + "-recyclarr",
		Environment:   env,
		Volumes:       []string{filepath.Join(c.Installation.Root, "config", "recyclarr") + ":/config"},
		Restart:       "no",
		Networks:      []string{"arrpilot"},
		Profiles:      []string{"tools"},
		Labels:        map[string]string{"io.arrpilot.managed": "true", "io.arrpilot.service": "recyclarr"},
		SecurityOpt:   []string{"no-new-privileges:true"},
	}
}

// Caddyfile renders a reverse-proxy configuration for every enabled web
// service. Hostnames use the installation name, e.g. sonarr.home-media.local.
func Caddyfile(c config.Config) string {
	var b strings.Builder
	for _, named := range c.EnabledServices() {
		if named.ID == "caddy" || named.ID == "gluetun" {
			continue
		}
		target := named.ID
		port := internalPort(named.ID, named.Service)
		if routedThroughGluetun(c, named.ID) {
			target = "gluetun"
		}
		fmt.Fprintf(&b, "%s.%s.local {\n\treverse_proxy %s:%d\n}\n\n", named.ID, c.Installation.Name, target, port)
	}
	return strings.TrimSpace(b.String()) + "\n"
}

func image(s config.Service, id string) string {
	if s.Image != "" {
		return s.Image
	}
	return "lscr.io/linuxserver/" + id + ":latest"
}

func WriteAssets(c config.Config) ([]string, error) {
	if err := PrepareDirectories(c); err != nil {
		return nil, err
	}
	root := filepath.Join(c.Installation.Root, "compose")
	if err := os.MkdirAll(root, 0750); err != nil {
		return nil, err
	}
	compose, err := Generate(c)
	if err != nil {
		return nil, err
	}
	envExample := "# Add secret values here only for unattended deployment. Never commit this file.\n"
	if c.Services.Gluetun.Enabled {
		envExample += "\n# Gluetun VPN (used for the VPN_SERVICE_PROVIDER placeholder in compose.yaml)\nARRPILOT_VPN_SERVICE_PROVIDER=\n"
	}
	files := map[string][]byte{
		"compose.yaml":        compose,
		".env":                []byte("# ArrPilot manages non-secret runtime settings. Secrets are stored separately.\n"),
		".env.example":        []byte(envExample),
		"README.generated.md": []byte(generatedReadme(c)),
	}
	if c.Services.Caddy.Enabled {
		p := filepath.Join(c.Installation.Root, "config", "caddy", "Caddyfile")
		if err := atomicWrite(p, []byte(Caddyfile(c)), 0600); err != nil {
			return nil, err
		}
	}
	if c.Quality.Recyclarr.Enabled {
		rendered, err := quality.RenderRecyclarr(c)
		if err != nil {
			return nil, err
		}
		p := filepath.Join(c.Installation.Root, "config", "recyclarr", "recyclarr.yaml")
		if err := atomicWrite(p, rendered, 0600); err != nil {
			return nil, err
		}
	}
	var paths []string
	for name, data := range files {
		path := filepath.Join(root, name)
		if err := atomicWrite(path, data, 0600); err != nil {
			return nil, err
		}
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths, nil
}

func PrepareDirectories(c config.Config) error {
	dirs := []string{c.Installation.Root, c.Paths.Data, c.Paths.Downloads, c.Paths.Incomplete, c.Paths.Movies, c.Paths.Television, c.Paths.Backups}
	if c.Paths.Music != "" {
		dirs = append(dirs, c.Paths.Music)
	}
	if c.Services.Caddy.Enabled {
		dirs = append(dirs, filepath.Join(c.Installation.Root, "caddy", "data"))
	}
	if c.Quality.Recyclarr.Enabled {
		dirs = append(dirs, filepath.Join(c.Installation.Root, "config", "recyclarr"))
	}
	for _, named := range c.EnabledServices() {
		if named.ID == "gluetun" {
			continue
		}
		dirs = append(dirs, filepath.Join(c.Installation.Root, "config", named.ID))
	}
	for _, path := range dirs {
		if err := os.MkdirAll(path, 0750); err != nil {
			return fmt.Errorf("create %s: %w", path, err)
		}
	}
	return nil
}

func atomicWrite(path string, b []byte, mode os.FileMode) error {
	temp := path + ".tmp"
	if err := os.WriteFile(temp, b, mode); err != nil {
		return err
	}
	return os.Rename(temp, path)
}
func generatedReadme(c config.Config) string {
	return "# " + c.Installation.Name + "\n\nGenerated by ArrPilot. Start: `docker compose -f compose.yaml up -d`. Stop: `docker compose -f compose.yaml down`. Config root: `" + c.Installation.Root + "`. Data is consistently mounted at `/data`. Back up the configuration directory before updates.\n"
}
func ComposePath(c config.Config) string {
	return filepath.Join(c.Installation.Root, "compose", "compose.yaml")
}
func ProjectDirectory(c config.Config) string { return filepath.Dir(ComposePath(c)) }
func RedactedPreview(c config.Config) (string, error) {
	b, e := Generate(c)
	return strings.TrimSpace(string(b)), e
}
