package validation

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/NolanCotter/arrpilot/internal/config"
	"github.com/NolanCotter/arrpilot/internal/deploy"
	"github.com/NolanCotter/arrpilot/internal/integrations"
)

// verifyTimeout bounds how long Verify waits for a freshly started
// service to begin answering; verifyPollInterval is the retry gap.
// LinuxServer first-boot init can take well over a minute.
var (
	verifyTimeout      = 180 * time.Second
	verifyPollInterval = 2 * time.Second
)

type Check struct {
	Name   string `json:"name"`
	Status string `json:"status"` // pass, fail, or warn
	Detail string `json:"detail"`
}
type Report struct {
	Checks []Check `json:"checks"`
}

func (r Report) Failed() bool {
	for _, c := range r.Checks {
		if c.Status == "fail" {
			return true
		}
	}
	return false
}

// Verify probes every enabled service through its integration adapter.
// keys are looked up by catalog service ID ("sonarr", "jellyfin", ...).
func Verify(ctx context.Context, c config.Config, keys map[string]string) Report {
	client := integrations.NewClient()
	var report Report
	for _, named := range c.EnabledServices() {
		if named.ID == "configarr" {
			// Configarr is a one-shot tools-profile job with no HTTP
			// listener, so an HTTP probe can never succeed. Verify the
			// generated configuration instead; `arrpilot configarr` runs
			// the actual sync.
			p := filepath.Join(c.Installation.Root, "config", "configarr", "config.yml")
			if _, err := os.Stat(p); err != nil {
				report.Checks = append(report.Checks, Check{named.DisplayName + " job", "fail", "generated configuration missing: " + p})
			} else {
				report.Checks = append(report.Checks, Check{named.DisplayName + " job", "pass", "tool job rendered; run `arrpilot configarr` to sync"})
			}
			continue
		}
		svc := integrations.ForService(named.ID, client)
		inst := integrations.Instance{ID: named.ID, BaseURL: endpoint(named.Service.Port), APIKey: keys[named.ID]}
		if named.ID == "qbittorrent" {
			// qBittorrent validates the Host header port against its
			// listening port; present the internal endpoint's.
			inst.HostHeader = fmt.Sprintf("127.0.0.1:%d", deploy.InternalPort(named.ID, named.Service))
		}
		e := probeWithRetry(ctx, svc, inst)
		if e != nil {
			report.Checks = append(report.Checks, Check{named.DisplayName + " API", "fail", e.Error()})
		} else {
			report.Checks = append(report.Checks, Check{named.DisplayName + " API", "pass", "authenticated and reachable"})
		}
	}
	sort.Slice(report.Checks, func(i, j int) bool { return report.Checks[i].Name < report.Checks[j].Name })
	return report
}

// Warn appends a non-fatal check, used for optional Phase 2+ wiring that was
// skipped because a token was not supplied.
func (r *Report) Warn(name, detail string) {
	r.Checks = append(r.Checks, Check{Name: name, Status: "warn", Detail: detail})
	sort.Slice(r.Checks, func(i, j int) bool { return r.Checks[i].Name < r.Checks[j].Name })
}

func endpoint(port int) string { return fmt.Sprintf("http://127.0.0.1:%d", port) }

// probeWithRetry polls TestConnection until it succeeds, the verify
// timeout elapses, or the context ends. Freshly started containers
// need a grace period before their HTTP listener accepts probes.
func probeWithRetry(ctx context.Context, svc integrations.Service, inst integrations.Instance) error {
	deadline := time.Now().Add(verifyTimeout)
	for {
		err := svc.TestConnection(ctx, inst)
		if err == nil {
			return nil
		}
		if ctx.Err() != nil || !time.Now().Before(deadline) {
			return err
		}
		timer := time.NewTimer(verifyPollInterval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}
