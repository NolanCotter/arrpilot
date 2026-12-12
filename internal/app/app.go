package app

import (
	"context"
	"fmt"
	"github.com/NolanCotter/arrpilot/internal/config"
	"github.com/NolanCotter/arrpilot/internal/deploy"
	"github.com/NolanCotter/arrpilot/internal/discovery"
	"github.com/NolanCotter/arrpilot/internal/integrations"
	"github.com/NolanCotter/arrpilot/internal/transaction"
	"github.com/NolanCotter/arrpilot/internal/validation"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Plan struct {
	Scan     discovery.Report `json:"scan"`
	Compose  string           `json:"compose"`
	Warnings []string         `json:"warnings"`
}

func MakePlan(ctx context.Context, c config.Config) (Plan, error) {
	if e := c.Validate(); e != nil {
		return Plan{}, e
	}
	compose, e := deploy.RedactedPreview(c)
	if e != nil {
		return Plan{}, e
	}
	p := Plan{Scan: discovery.Scan(ctx, c), Compose: compose}
	if c.Network.Exposure == "lan" {
		p.Warnings = append(p.Warnings, "Administrative interfaces bind to all LAN addresses; do not expose them through router port forwarding.")
	}
	for _, port := range p.Scan.Ports {
		if !port.Available {
			p.Warnings = append(p.Warnings, fmt.Sprintf("port %d is unavailable: %s", port.Port, port.Detail))
		}
	}
	return p, nil
}
func Install(ctx context.Context, c config.Config, dryRun bool) (validation.Report, error) {
	p, e := MakePlan(ctx, c)
	if e != nil {
		return validation.Report{}, e
	}
	if dryRun {
		return validation.Report{}, nil
	}
	for _, port := range p.Scan.Ports {
		if !port.Available {
			return validation.Report{}, fmt.Errorf("port %d is unavailable: %s", port.Port, port.Detail)
		}
	}
	files, e := deploy.WriteAssets(c)
	if e != nil {
		return validation.Report{}, fmt.Errorf("write generated assets: %w", e)
	}
	j := transaction.New(deploy.ProjectDirectory(c), deploy.ComposePath(c), files)
	if e = transaction.Save(c.Installation.Root, j); e != nil {
		return validation.Report{}, e
	}
	runner := deploy.CommandRunner{}
	if e = deploy.Validate(ctx, c, runner); e != nil {
		return fail(c, j, e)
	}
	if e = deploy.Apply(ctx, c, runner); e != nil {
		return fail(c, j, e)
	}
	keys, e := waitForKeys(ctx, c)
	if e != nil {
		return fail(c, j, e)
	}
	if err := configurePhase1(ctx, c, keys); err != nil {
		return fail(c, j, err)
	}
	report := validation.Verify(ctx, c, keys)
	if report.Failed() {
		return fail(c, j, fmt.Errorf("verification failed"))
	}
	j.Status = "complete"
	if e = transaction.Save(c.Installation.Root, j); e != nil {
		return report, e
	}
	return report, nil
}
func configurePhase1(ctx context.Context, c config.Config, keys map[string]string) error {
	password := os.Getenv("ARRPILOT_QBIT_PASSWORD")
	if c.Services.QBittorrent.Enabled && strings.TrimSpace(password) == "" {
		return fmt.Errorf("ARRPILOT_QBIT_PASSWORD is required to configure qBittorrent safely; generated credentials are not persisted in Phase 1")
	}
	if !c.Services.QBittorrent.Enabled {
		return nil
	}
	user := os.Getenv("ARRPILOT_QBIT_USERNAME")
	if user == "" {
		user = "admin"
	}
	qbit, err := integrations.LoginQBittorrent(ctx, endpoint(c.Services.QBittorrent.Port), user, password)
	if err != nil {
		return err
	}
	if err = qbit.Configure(ctx, map[string]string{"sonarr": "/data/torrents/complete/tv", "radarr": "/data/torrents/complete/movies"}, "/data/torrents/incomplete"); err != nil {
		return err
	}
	qbitInternal := integrations.Instance{BaseURL: internalEndpoint("qbittorrent", c.Services.QBittorrent.Port)}
	if c.Services.Sonarr.Enabled {
		s := integrations.ArrService{Name: "Sonarr", Client: integrations.NewClient()}
		instance := integrations.Instance{BaseURL: endpoint(c.Services.Sonarr.Port), APIKey: keys["sonarr"]}
		if err = s.ConfigureDownloadClient(ctx, instance, qbitInternal, user, password, "sonarr"); err != nil {
			return err
		}
		if err = s.AddRootFolder(ctx, instance, "/data/media/tv"); err != nil {
			return err
		}
	}
	if c.Services.Radarr.Enabled {
		r := integrations.ArrService{Name: "Radarr", Client: integrations.NewClient()}
		instance := integrations.Instance{BaseURL: endpoint(c.Services.Radarr.Port), APIKey: keys["radarr"]}
		if err = r.ConfigureDownloadClient(ctx, instance, qbitInternal, user, password, "radarr"); err != nil {
			return err
		}
		if err = r.AddRootFolder(ctx, instance, "/data/media/movies"); err != nil {
			return err
		}
	}
	if c.Services.Prowlarr.Enabled {
		p := integrations.Prowlarr{Client: integrations.NewClient()}
		i := integrations.Instance{BaseURL: endpoint(c.Services.Prowlarr.Port), APIKey: keys["prowlarr"]}
		if c.Services.Sonarr.Enabled {
			if err = p.AddApplication(ctx, i, "Sonarr", "Sonarr", internalEndpoint("sonarr", c.Services.Sonarr.Port), keys["sonarr"]); err != nil {
				return err
			}
		}
		if c.Services.Radarr.Enabled {
			if err = p.AddApplication(ctx, i, "Radarr", "Radarr", internalEndpoint("radarr", c.Services.Radarr.Port), keys["radarr"]); err != nil {
				return err
			}
		}
	}
	return nil
}
func endpoint(port int) string { return fmt.Sprintf("http://127.0.0.1:%d", port) }
func internalEndpoint(service string, port int) string {
	return fmt.Sprintf("http://%s:%d", service, port)
}
func fail(c config.Config, j transaction.Journal, cause error) (validation.Report, error) {
	j.Status = "failed"
	j.Failure = cause.Error()
	_ = transaction.Save(c.Installation.Root, j)
	return validation.Report{}, cause
}
func Rollback(ctx context.Context, c config.Config) error {
	j, e := transaction.Load(c.Installation.Root)
	if e != nil {
		return fmt.Errorf("load transaction: %w", e)
	}
	if e = deploy.Down(ctx, c, deploy.CommandRunner{}); e != nil {
		return e
	}
	j.Status = "rolled_back"
	return transaction.Save(c.Installation.Root, j)
}
func waitForKeys(ctx context.Context, c config.Config) (map[string]string, error) {
	keys := map[string]string{}
	pending := []string{}
	for _, x := range []struct {
		enabled bool
		id      string
	}{{c.Services.Sonarr.Enabled, "sonarr"}, {c.Services.Radarr.Enabled, "radarr"}, {c.Services.Prowlarr.Enabled, "prowlarr"}} {
		if x.enabled {
			pending = append(pending, x.id)
		}
	}
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for len(pending) > 0 {
		next := pending[:0]
		for _, id := range pending {
			key, e := integrations.DiscoverArrAPIKey(c, id)
			if e != nil {
				next = append(next, id)
				continue
			}
			keys[id] = key
		}
		pending = next
		if len(pending) == 0 {
			break
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("timed out waiting for API keys (%v): %w", pending, ctx.Err())
		case <-ticker.C:
		}
	}
	return keys, nil
}
func Backup(c config.Config, destination string) error {
	if destination == "" {
		destination = filepath.Join(c.Paths.Backups, "arrpilot-state")
	}
	if e := os.MkdirAll(destination, 0750); e != nil {
		return e
	}
	for _, file := range []string{filepath.Join(c.Installation.Root, "compose", "compose.yaml"), filepath.Join(c.Installation.Root, "state", "transaction.json")} {
		if b, e := os.ReadFile(file); e == nil {
			if e = os.WriteFile(filepath.Join(destination, filepath.Base(file)), b, 0600); e != nil {
				return e
			}
		}
	}
	return nil
}
