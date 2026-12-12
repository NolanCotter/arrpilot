package deploy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NolanCotter/arrpilot/internal/config"
)

func TestJellyfinUsesDataMountAndHostPort(t *testing.T) {
	c := config.Default()
	c.Services.Jellyfin.Enabled = true
	y, _ := Generate(c)
	s := string(y)
	if !strings.Contains(s, "jellyfin:") {
		t.Fatal("jellyfin service missing")
	}
	if !strings.Contains(s, "8096:8096") {
		t.Fatalf("expected 8096:8096 mapping:\n%s", s)
	}
	if strings.Count(s, ":/data") != 5 {
		t.Fatalf("expected 5 /data mounts (4 phase-1 + jellyfin):\n%s", s)
	}
}

func TestEmbyHostPortDiffersFromContainerPort(t *testing.T) {
	c := config.Default()
	c.Services.Emby.Enabled = true
	y, _ := Generate(c)
	if !strings.Contains(string(y), "8097:8096") {
		t.Fatalf("expected 8097:8096 mapping:\n%s", y)
	}
}

func TestGluetunRoutesQBittorrent(t *testing.T) {
	c := config.Default()
	c.Services.Gluetun.Enabled = true
	y, _ := Generate(c)
	s := string(y)
	if !strings.Contains(s, "network_mode: service:gluetun") {
		t.Fatalf("qbittorrent must share gluetun namespace:\n%s", s)
	}
	if !strings.Contains(s, "NET_ADMIN") {
		t.Fatalf("gluetun needs NET_ADMIN:\n%s", s)
	}
	if !strings.Contains(s, "6881:6881") {
		t.Fatalf("torrent ports must be published on gluetun:\n%s", s)
	}
}

func TestCaddyPublishes80And443AndCaddyfile(t *testing.T) {
	c := config.Default()
	c.Services.Caddy.Enabled = true
	c.Services.Jellyfin.Enabled = true
	y, _ := Generate(c)
	s := string(y)
	if !strings.Contains(s, "caddy:") || !strings.Contains(s, "443:443") {
		t.Fatalf("caddy service incomplete:\n%s", s)
	}
	cf := Caddyfile(c)
	if !strings.Contains(cf, "jellyfin.home-media.local") || !strings.Contains(cf, "reverse_proxy jellyfin:8096") {
		t.Fatalf("unexpected Caddyfile:\n%s", cf)
	}
	if strings.Contains(cf, "caddy.home-media.local") {
		t.Fatal("caddy must not proxy to itself")
	}
}

func TestRecyclarrIsToolsProfileOnly(t *testing.T) {
	c := config.Default()
	c.Quality.Recyclarr.Enabled = true
	c.Quality.Recyclarr.Schedule = "0 4 * * 0"
	y, _ := Generate(c)
	s := string(y)
	if !strings.Contains(s, "recyclarr:") || !strings.Contains(s, "- tools") {
		t.Fatalf("recyclarr must be a tools-profile service:\n%s", s)
	}
}

func TestWriteAssetsGeneratesCaddyfileAndRecyclarrConfig(t *testing.T) {
	root := t.TempDir()
	c := config.Default()
	c.Installation.Root = root
	c.Paths.Data = filepath.Join(root, "data")
	c.Paths.Downloads = filepath.Join(root, "data", "torrents")
	c.Paths.Incomplete = filepath.Join(root, "data", "torrents", "incomplete")
	c.Paths.Movies = filepath.Join(root, "data", "media", "movies")
	c.Paths.Television = filepath.Join(root, "data", "media", "tv")
	c.Paths.Music = filepath.Join(root, "data", "media", "music")
	c.Paths.Backups = filepath.Join(root, "data", "backups")
	c.Services.Caddy.Enabled = true
	c.Quality.Recyclarr.Enabled = true
	c.Quality.Recyclarr.Schedule = "0 4 * * 0"
	if _, err := WriteAssets(c); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{
		filepath.Join(root, "config", "caddy", "Caddyfile"),
		filepath.Join(root, "config", "recyclarr", "recyclarr.yaml"),
		filepath.Join(root, "compose", "compose.yaml"),
	} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("expected generated file %s: %v", p, err)
		}
	}
}

func TestDisabledExtendedServicesAbsent(t *testing.T) {
	y, _ := Generate(config.Default())
	s := string(y)
	for _, id := range []string{"jellyfin:", "plex:", "emby:", "gluetun:", "caddy:", "homarr:", "lidarr:", "sabnzbd:", "seerr:", "bazarr:", "requestrr:", "configarr:"} {
		if strings.Contains(s, id) {
			t.Fatalf("disabled service %s emitted", id)
		}
	}
}
