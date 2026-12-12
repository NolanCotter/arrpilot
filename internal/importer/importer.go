// Package importer detects an existing ArrPilot-style installation (service
// config directories and/or a Compose file) and produces the equivalent
// declarative configuration. It only reads; it never modifies the source.
package importer

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/NolanCotter/arrpilot/internal/config"
	"gopkg.in/yaml.v3"
)

// Report summarizes what was detected during an import.
type Report struct {
	ComposePath string   `json:"composePath,omitempty"`
	Detected    []string `json:"detected"`
	Skipped     []string `json:"skipped"`
}

type composeDoc struct {
	Name     string                       `yaml:"name"`
	Services map[string]composeServiceRaw `yaml:"services"`
}
type composeServiceRaw struct {
	Image   string   `yaml:"image"`
	Ports   []string `yaml:"ports"`
	Volumes []string `yaml:"volumes"`
	Env     []string `yaml:"environment"`
}

func candidateComposePaths(root string) []string {
	return []string{
		filepath.Join(root, "compose", "compose.yaml"),
		filepath.Join(root, "compose.yaml"),
		filepath.Join(root, "docker-compose.yaml"),
		filepath.Join(root, "docker-compose.yml"),
	}
}

func setService(c *config.Config, id string, spec config.Service) {
	switch id {
	case "sonarr":
		c.Services.Sonarr = spec
	case "radarr":
		c.Services.Radarr = spec
	case "prowlarr":
		c.Services.Prowlarr = spec
	case "qbittorrent":
		c.Services.QBittorrent = spec
	case "jellyfin":
		c.Services.Jellyfin = spec
	case "seerr":
		c.Services.Seerr = spec
	case "bazarr":
		c.Services.Bazarr = spec
	case "lidarr":
		c.Services.Lidarr = spec
	case "sabnzbd":
		c.Services.SABnzbd = spec
	case "plex":
		c.Services.Plex = spec
	case "emby":
		c.Services.Emby = spec
	case "requestrr":
		c.Services.Requestrr = spec
	case "configarr":
		c.Services.Configarr = spec
	case "gluetun":
		c.Services.Gluetun = spec
	case "caddy":
		c.Services.Caddy = spec
	case "homarr":
		c.Services.Homarr = spec
	}
}

func hostPort(mapping string) int {
	parts := strings.Split(mapping, ":")
	if len(parts) < 2 {
		return 0
	}
	p, err := strconv.Atoi(strings.TrimSpace(strings.Split(parts[len(parts)-2], "/")[0]))
	if err != nil {
		return 0
	}
	return p
}

func dataHostPath(volumes []string) string {
	for _, v := range volumes {
		parts := strings.SplitN(v, ":", 2)
		if len(parts) == 2 && strings.TrimSpace(parts[1]) == "/data" {
			return parts[0]
		}
	}
	return ""
}

// Import inspects root and returns the equivalent ArrPilot configuration.
func Import(root string) (config.Config, Report, error) {
	info, err := os.Stat(root)
	if err != nil {
		return config.Config{}, Report{}, fmt.Errorf("import source: %w", err)
	}
	if !info.IsDir() {
		return config.Config{}, Report{}, fmt.Errorf("import source %s is not a directory", root)
	}
	c := config.Default()
	c.Installation.Root = root
	c.Paths.Data = filepath.Join(root, "data")
	report := Report{}
	known := map[string]bool{}
	for _, named := range c.Services.List() {
		known[named.ID] = true
	}

	// 1. Compose file detection (images, ports, data path, name, TZ/PUID).
	for _, p := range candidateComposePaths(root) {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var doc composeDoc
		if err := yaml.Unmarshal(b, &doc); err != nil {
			return config.Config{}, report, fmt.Errorf("parse %s: %w", p, err)
		}
		report.ComposePath = p
		if doc.Name != "" {
			c.Installation.Name = doc.Name
		}
		ids := make([]string, 0, len(doc.Services))
		for id := range doc.Services {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			svc := doc.Services[id]
			if !known[id] {
				report.Skipped = append(report.Skipped, fmt.Sprintf("%s: not in ArrPilot catalog", id))
				continue
			}
			if named, ok := c.ServiceByID(id); ok {
				spec := named.Service
				spec.Enabled = true
				if svc.Image != "" {
					spec.Image = svc.Image
				}
				for _, m := range svc.Ports {
					if hp := hostPort(m); hp != 0 {
						spec.Port = hp
						break
					}
				}
				setService(&c, id, spec)
				report.Detected = append(report.Detected, id+" (from compose)")
			}
			if dp := dataHostPath(svc.Volumes); dp != "" && (id == "sonarr" || id == "radarr" || c.Paths.Data == filepath.Join(root, "data")) {
				c.Paths.Data = dp
			}
			for _, e := range svc.Env {
				switch {
				case strings.HasPrefix(e, "TZ="):
					c.Installation.Timezone = strings.TrimPrefix(e, "TZ=")
				case strings.HasPrefix(e, "PUID="):
					if n, err := strconv.Atoi(strings.TrimPrefix(e, "PUID=")); err == nil {
						c.Installation.PUID = n
					}
				case strings.HasPrefix(e, "PGID="):
					if n, err := strconv.Atoi(strings.TrimPrefix(e, "PGID=")); err == nil {
						c.Installation.PGID = n
					}
				}
			}
		}
		break
	}

	// 2. Config-directory detection for services not in any Compose file.
	for _, named := range c.Services.List() {
		dir := filepath.Join(root, "config", named.ID)
		if _, err := os.Stat(dir); err != nil {
			continue
		}
		cur, _ := c.ServiceByID(named.ID)
		if !cur.Service.Enabled {
			spec := cur.Service
			spec.Enabled = true
			setService(&c, named.ID, spec)
			report.Detected = append(report.Detected, named.ID+" (config directory)")
		}
		detail := named.ID + ": config directory present"
		switch named.ID {
		case "sonarr", "radarr", "prowlarr", "lidarr":
			if _, err := os.Stat(filepath.Join(dir, "config.xml")); err == nil {
				detail += ", config.xml present"
			}
		case "sabnzbd":
			if _, err := os.Stat(filepath.Join(dir, "sabnzbd.ini")); err == nil {
				detail += ", sabnzbd.ini present"
			}
		}
		report.Detected = append(report.Detected, detail)
	}

	// Derive media paths from the detected data root when it was found in
	// Compose; otherwise keep the defaults under the import root.
	data := c.Paths.Data
	c.Paths.Downloads = filepath.Join(data, "torrents")
	c.Paths.Incomplete = filepath.Join(data, "torrents", "incomplete")
	c.Paths.Movies = filepath.Join(data, "media", "movies")
	c.Paths.Television = filepath.Join(data, "media", "tv")
	c.Paths.Music = filepath.Join(data, "media", "music")
	c.Paths.Backups = filepath.Join(data, "backups")

	if err := c.Validate(); err != nil {
		return c, report, fmt.Errorf("imported configuration is invalid: %w", err)
	}
	return c, report, nil
}
