package importer

import (
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestImportFromComposeAndConfigDirs(t *testing.T) {
	root := t.TempDir()
	compose := `
name: existing-media
services:
  sonarr:
    image: lscr.io/linuxserver/sonarr:1.2.3
    ports: ["8989:8989"]
    volumes: ["` + root + `/config/sonarr:/config", "` + root + `/data:/data"]
    environment: ["TZ=Europe/London", "PUID=1001"]
  jellyfin:
    image: lscr.io/linuxserver/jellyfin:latest
    ports: ["8096:8096"]
  mystery:
    image: example/mystery:latest
`
	writeFile(t, filepath.Join(root, "compose.yaml"), compose)
	writeFile(t, filepath.Join(root, "config", "sonarr", "config.xml"), "<Config><ApiKey>x</ApiKey></Config>")
	writeFile(t, filepath.Join(root, "config", "radarr", "config.xml"), "<Config><ApiKey>y</ApiKey></Config>")

	c, report, err := Import(root)
	if err != nil {
		t.Fatal(err)
	}
	if c.Installation.Name != "existing-media" {
		t.Fatalf("name = %q", c.Installation.Name)
	}
	if c.Installation.Timezone != "Europe/London" || c.Installation.PUID != 1001 {
		t.Fatalf("env import failed: %s %d", c.Installation.Timezone, c.Installation.PUID)
	}
	if !c.Services.Sonarr.Enabled || c.Services.Sonarr.Image != "lscr.io/linuxserver/sonarr:1.2.3" {
		t.Fatal("sonarr not imported with image")
	}
	if !c.Services.Jellyfin.Enabled {
		t.Fatal("jellyfin not imported")
	}
	if !c.Services.Radarr.Enabled {
		t.Fatal("radarr not imported from config dir")
	}
	if c.Paths.Data != filepath.Join(root, "data") {
		t.Fatalf("data path = %s", c.Paths.Data)
	}
	foundSkip := false
	for _, s := range report.Skipped {
		if s == "mystery: not in ArrPilot catalog" {
			foundSkip = true
		}
	}
	if !foundSkip {
		t.Fatalf("expected mystery in skipped, got %v", report.Skipped)
	}
}

func TestImportMissingRoot(t *testing.T) {
	if _, _, err := Import(filepath.Join(t.TempDir(), "nope")); err == nil {
		t.Fatal("expected error for missing root")
	}
}
