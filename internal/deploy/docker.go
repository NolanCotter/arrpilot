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
	// --wait blocks until containers are running/healthy instead of
	// returning as soon as they are created; the subsequent
	// verification probes would otherwise race slow-starting services.
	// Tools-profile jobs (Configarr) are one-shot: `compose up` would
	// either fail on their exit or report "no service selected" when a
	// job is the only enabled service, so start the long-running
	// services by name.
	names := longRunningServices(c)
	if len(names) == 0 {
		return nil
	}
	args := []string{"up", "-d", "--wait", "--wait-timeout", "300", "--remove-orphans"}
	if len(names) != len(c.EnabledServices()) {
		args = append(args, names...)
	}
	return compose(ctx, c, r, args...)
}

// toolsJob reports whether a catalog service is rendered as a one-shot
// tools-profile job rather than a long-running container.
func toolsJob(id string) bool { return id == "configarr" }

// longRunningServices lists the enabled services started by `compose up`.
func longRunningServices(c config.Config) []string {
	var names []string
	for _, named := range c.EnabledServices() {
		if toolsJob(named.ID) {
			continue
		}
		names = append(names, named.ID)
	}
	return names
}
func Down(ctx context.Context, c config.Config, r Runner) error {
	return compose(ctx, c, r, "down", "--remove-orphans")
}
func Validate(ctx context.Context, c config.Config, r Runner) error {
	return compose(ctx, c, r, "config", "--quiet")
}

// Pull fetches fresh images for the project without starting anything.
func Pull(ctx context.Context, c config.Config, r Runner) error {
	return compose(ctx, c, r, "pull")
}

// Logs returns recent Compose logs, optionally restricted to one service.
func Logs(ctx context.Context, c config.Config, r Runner, service string) (string, error) {
	args := []string{"logs", "--no-color", "--tail=200"}
	if strings.TrimSpace(service) != "" {
		args = append(args, service)
	}
	out, err := composeOutput(ctx, c, r, args...)
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// RunRecyclarr executes a one-off Recyclarr sync through the tools profile.
func RunRecyclarr(ctx context.Context, c config.Config, r Runner) error {
	return compose(ctx, c, r, "run", "--rm", "recyclarr", "sync")
}

// RunConfigarr executes a one-off Configarr sync through the tools profile.
// Configarr is a batch job (no HTTP listener), so it is started with
// `compose run` instead of `compose up`.
func RunConfigarr(ctx context.Context, c config.Config, r Runner) error {
	return compose(ctx, c, r, "run", "--rm", "configarr")
}

func compose(ctx context.Context, c config.Config, r Runner, args ...string) error {
	_, err := composeOutput(ctx, c, r, args...)
	return err
}

func composeOutput(ctx context.Context, c config.Config, r Runner, args ...string) ([]byte, error) {
	a := append([]string{"compose", "-f", ComposePath(c)}, args...)
	out, err := r.Run(ctx, "docker", a...)
	if err != nil {
		return out, fmt.Errorf("docker %s: %w: %s", strings.Join(a, " "), err, strings.TrimSpace(string(out)))
	}
	return out, nil
}
