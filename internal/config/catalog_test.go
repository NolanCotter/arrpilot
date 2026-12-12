package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCatalogListsAllServices(t *testing.T) {
	c := Default()
	list := c.Services.List()
	if len(list) != 16 {
		t.Fatalf("expected 16 catalog services, got %d", len(list))
	}
	for _, s := range list {
		if s.Service.Port == 0 {
			t.Fatalf("service %s has no default port", s.ID)
		}
		if s.Service.Image == "" {
			t.Fatalf("service %s has no default image", s.ID)
		}
	}
}

func TestDefaultEnablesOnlyPhase1(t *testing.T) {
	enabled := Default().EnabledServices()
	if len(enabled) != 4 {
		t.Fatalf("expected 4 default-enabled services, got %d (%v)", len(enabled), enabled)
	}
}

func TestUnknownQualityPresetRejected(t *testing.T) {
	c := Default()
	c.Quality.Preset = "nope"
	if err := c.Validate(); err == nil {
		t.Fatal("expected unknown preset to be rejected")
	}
}

func TestRecyclarrRequiresSchedule(t *testing.T) {
	c := Default()
	c.Quality.Recyclarr.Enabled = true
	if err := c.Validate(); err == nil {
		t.Fatal("expected missing recyclarr schedule to be rejected")
	}
	c.Quality.Recyclarr.Schedule = "0 4 * * 0"
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestLidarrRequiresMusicPath(t *testing.T) {
	c := Default()
	c.Services.Lidarr.Enabled = true
	c.Paths.Music = ""
	if err := c.Validate(); err == nil {
		t.Fatal("expected missing music path to be rejected")
	}
}

func TestExtendedDuplicatePortRejected(t *testing.T) {
	c := Default()
	c.Services.Jellyfin.Enabled = true
	c.Services.Emby.Enabled = true
	c.Services.Emby.Port = c.Services.Jellyfin.Port
	if err := c.Validate(); err == nil {
		t.Fatal("expected jellyfin/emby port conflict to be rejected")
	}
}

func TestLoadOldConfigGetsDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "old.yaml")
	body := "version: 1\ninstallation:\n  name: x\n  root: " + dir + "\npaths:\n  data: " + dir + "\n  downloads: " + dir + "/dl\n  incomplete: " + dir + "/dl/inc\n  movies: " + dir + "/movies\n  television: " + dir + "/tv\n  backups: " + dir + "/backups\nservices:\n  sonarr: {enabled: true, port: 8989}\nnetwork:\n  exposure: localhost\n"
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	c, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if c.Quality.Preset != "balanced" {
		t.Fatalf("expected default preset, got %q", c.Quality.Preset)
	}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
}
