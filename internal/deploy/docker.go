package deploy

import (
	"context"
	"fmt"
	"os/exec"
	"strings"

	"github.com/NolanCotter/arrpilot/internal/config"
)

type Runner interface {
	Run(context.Context, string, ...string) ([]byte, error)
}
type CommandRunner struct{}

func (CommandRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, name, args...).CombinedOutput()
}

func Apply(ctx context.Context, c config.Config, r Runner) error {
	return compose(ctx, c, r, "up", "-d", "--remove-orphans")
}
func Down(ctx context.Context, c config.Config, r Runner) error {
	return compose(ctx, c, r, "down", "--remove-orphans")
}
func Validate(ctx context.Context, c config.Config, r Runner) error {
	return compose(ctx, c, r, "config", "--quiet")
}
func compose(ctx context.Context, c config.Config, r Runner, args ...string) error {
	a := append([]string{"compose", "-f", ComposePath(c)}, args...)
	out, err := r.Run(ctx, "docker", a...)
	if err != nil {
		return fmt.Errorf("docker %s: %w: %s", strings.Join(a, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}
