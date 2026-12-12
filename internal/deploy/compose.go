package deploy

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/NolanCotter/arrpilot/internal/config"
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

func Generate(c config.Config) ([]byte, error) { return yaml.Marshal(Build(c)) }
func Build(c config.Config) Compose {
	network := c.Installation.Name + "-network"
	compose := Compose{Name: c.Installation.Name, Services: map[string]Service{}, Networks: map[string]Network{"arrpilot": {Name: network}}}
	for _, item := range []struct {
		id        string
		s         config.Service
		configDir string
	}{{"sonarr", c.Services.Sonarr, "sonarr"}, {"radarr", c.Services.Radarr, "radarr"}, {"prowlarr", c.Services.Prowlarr, "prowlarr"}} {
		if item.s.Enabled {
			compose.Services[item.id] = arrService(c, item.id, item.s, item.configDir)
		}
	}
	if c.Services.QBittorrent.Enabled {
		compose.Services["qbittorrent"] = qbitService(c, network)
	}
	return compose
}
func arrService(c config.Config, id string, spec config.Service, configDir string) Service {
	return baseService(c, id, spec, configDir, "/config", nil)
}
func qbitService(c config.Config, network string) Service {
	s := baseService(c, "qbittorrent", c.Services.QBittorrent, "qbittorrent", "/config", []string{"WEBUI_PORT=8080", "TORRENTING_PORT=6881"})
	s.Ports = append(s.Ports, "6881:6881", "6881:6881/udp")
	return s
}
func baseService(c config.Config, id string, spec config.Service, configDir, containerConfig string, extra []string) Service {
	host := "127.0.0.1"
	if c.Network.Exposure == "lan" {
		host = "0.0.0.0"
	}
	env := []string{fmt.Sprintf("PUID=%d", c.Installation.PUID), fmt.Sprintf("PGID=%d", c.Installation.PGID), "TZ=" + c.Installation.Timezone}
	env = append(env, extra...)
	sort.Strings(env)
	return Service{Image: image(spec, id), ContainerName: c.Installation.Name + "-" + id, Environment: env, Volumes: []string{filepath.Join(c.Installation.Root, "config", configDir) + ":" + containerConfig, c.Paths.Data + ":/data"}, Ports: []string{fmt.Sprintf("%s:%d:%d", host, spec.Port, spec.Port)}, Restart: "unless-stopped", Networks: []string{"arrpilot"}, Labels: map[string]string{"io.arrpilot.managed": "true", "io.arrpilot.service": id}, SecurityOpt: []string{"no-new-privileges:true"}}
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
	files := map[string][]byte{"compose.yaml": compose, ".env": []byte("# ArrPilot manages non-secret runtime settings. Secrets are stored separately.\n"), ".env.example": []byte("# Add secret values here only for unattended deployment. Never commit this file.\n"), "README.generated.md": []byte(generatedReadme(c))}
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
	for _, path := range []string{c.Installation.Root, c.Paths.Data, c.Paths.Downloads, c.Paths.Incomplete, c.Paths.Movies, c.Paths.Television, c.Paths.Backups, filepath.Join(c.Installation.Root, "config", "sonarr"), filepath.Join(c.Installation.Root, "config", "radarr"), filepath.Join(c.Installation.Root, "config", "prowlarr"), filepath.Join(c.Installation.Root, "config", "qbittorrent")} {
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
