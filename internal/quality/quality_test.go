package quality

import (
	"strings"
	"testing"

	"github.com/NolanCotter/arrpilot/internal/config"
)

func TestApplySetsPreset(t *testing.T) {
	c, err := Apply(config.Default(), "remux-2160p")
	if err != nil {
		t.Fatal(err)
	}
	if c.Quality.Preset != "remux-2160p" {
		t.Fatalf("got %q", c.Quality.Preset)
	}
}

func TestApplyRejectsUnknownPreset(t *testing.T) {
	if _, err := Apply(config.Default(), "everything"); err == nil {
		t.Fatal("expected error for unknown preset")
	}
}

func TestRenderRecyclarrIncludesEnabledAppsOnly(t *testing.T) {
	c := config.Default()
	c.Services.Lidarr.Enabled = false
	b, err := RenderRecyclarr(c)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if !strings.Contains(s, "sonarr:") || !strings.Contains(s, "radarr:") {
		t.Fatalf("expected sonarr+radarr sections:\n%s", s)
	}
	if strings.Contains(s, "lidarr:") {
		t.Fatalf("lidarr must be omitted when disabled:\n%s", s)
	}
}

func TestRenderRecyclarrCustomPresetIsCommentOnly(t *testing.T) {
	c := config.Default()
	c.Quality.Preset = "custom"
	b, err := RenderRecyclarr(c)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "custom") {
		t.Fatalf("unexpected render: %s", b)
	}
}

func TestEveryConfigPresetExistsInWizard(t *testing.T) {
	for _, name := range config.QualityPresets {
		if _, ok := Lookup(name); !ok {
			t.Fatalf("config preset %q missing from quality.Presets", name)
		}
	}
}
