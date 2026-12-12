package integrations

import (
	"github.com/NolanCotter/arrpilot/internal/config"
	"os"
	"path/filepath"
	"testing"
)

func TestDiscoverArrAPIKey(t *testing.T) {
	root := t.TempDir()
	d := filepath.Join(root, "config", "sonarr")
	if e := os.MkdirAll(d, 0750); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(d, "config.xml"), []byte("<Config><ApiKey>token</ApiKey></Config>"), 0600); e != nil {
		t.Fatal(e)
	}
	c := config.Default()
	c.Installation.Root = root
	got, e := DiscoverArrAPIKey(c, "sonarr")
	if e != nil || got != "token" {
		t.Fatalf("%q %v", got, e)
	}
}
