package deploy

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/NolanCotter/arrpilot/internal/config"
)

type fakeRunner struct {
	got []string
	err error
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	f.got = append([]string{name}, args...)
	return nil, f.err
}
func TestApplyUsesCompose(t *testing.T) {
	f := &fakeRunner{}
	if err := Apply(context.Background(), config.Default(), f); err != nil {
		t.Fatal(err)
	}
	if f.got[1] != "compose" {
		t.Fatal(f.got)
	}
}
func TestApplyReturnsRunnerFailure(t *testing.T) {
	f := &fakeRunner{err: errors.New("no docker")}
	if err := Apply(context.Background(), config.Default(), f); err == nil {
		t.Fatal("wanted error")
	}
}

func TestApplyNamesLongRunningServicesWhenJobsMixedIn(t *testing.T) {
	c := config.Default()
	c.Services.Configarr.Enabled = true
	f := &fakeRunner{}
	if err := Apply(context.Background(), c, f); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(f.got, " ")
	if strings.Contains(joined, "configarr") {
		t.Fatalf("configarr must not be started by compose up: %s", joined)
	}
	for _, id := range []string{"sonarr", "radarr", "prowlarr", "qbittorrent"} {
		if !strings.Contains(joined, id) {
			t.Fatalf("compose up must still start %s: %s", id, joined)
		}
	}
}

func TestApplySkipsComposeUpWhenOnlyJobsEnabled(t *testing.T) {
	c := config.Default()
	c.Services = config.Services{Configarr: config.Service{Enabled: true, Port: 3100, Image: "ghcr.io/raydak-labs/configarr:latest"}}
	f := &fakeRunner{}
	if err := Apply(context.Background(), c, f); err != nil {
		t.Fatal(err)
	}
	if f.got != nil {
		t.Fatalf("expected no docker invocation, got %v", f.got)
	}
}
