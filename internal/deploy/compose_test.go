package deploy

import (
	"github.com/NolanCotter/arrpilot/internal/config"
	"strings"
	"testing"
)

func TestComposeUsesConsistentDataMount(t *testing.T) {
	c := config.Default()
	y, err := Generate(c)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(y), ":/data") != 4 {
		t.Fatalf("expected one /data mount per service: %s", y)
	}
}
func TestComposeOnlyIncludesEnabledServices(t *testing.T) {
	c := config.Default()
	c.Services.Prowlarr.Enabled = false
	y, _ := Generate(c)
	if strings.Contains(string(y), "prowlarr:") {
		t.Fatal("disabled service emitted")
	}
}
