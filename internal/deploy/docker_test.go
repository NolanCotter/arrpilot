package deploy

import (
	"context"
	"errors"
	"github.com/NolanCotter/arrpilot/internal/config"
	"testing"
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
