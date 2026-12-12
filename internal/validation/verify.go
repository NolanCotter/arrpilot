package validation

import (
	"context"
	"fmt"
	"sort"

	"github.com/NolanCotter/arrpilot/internal/config"
	"github.com/NolanCotter/arrpilot/internal/integrations"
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
		svc := integrations.ForService(named.ID, client)
		inst := integrations.Instance{ID: named.ID, BaseURL: endpoint(named.Service.Port), APIKey: keys[named.ID]}
		e := svc.TestConnection(ctx, inst)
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
