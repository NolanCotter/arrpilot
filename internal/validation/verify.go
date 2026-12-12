package validation

import (
	"context"
	"fmt"
	"github.com/NolanCotter/arrpilot/internal/config"
	"github.com/NolanCotter/arrpilot/internal/integrations"
	"sort"
	"strings"
)

type Check struct {
	Name   string `json:"name"`
	Status string `json:"status"`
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
func Verify(ctx context.Context, c config.Config, keys map[string]string) Report {
	client := integrations.NewClient()
	var report Report
	services := []struct {
		enabled   bool
		name, url string
		service   integrations.Service
	}{{c.Services.Sonarr.Enabled, "Sonarr", endpoint(c.Services.Sonarr.Port), integrations.ArrService{Name: "Sonarr", Client: client}}, {c.Services.Radarr.Enabled, "Radarr", endpoint(c.Services.Radarr.Port), integrations.ArrService{Name: "Radarr", Client: client}}, {c.Services.Prowlarr.Enabled, "Prowlarr", endpoint(c.Services.Prowlarr.Port), integrations.Prowlarr{Client: client}}, {c.Services.QBittorrent.Enabled, "qBittorrent", endpoint(c.Services.QBittorrent.Port), integrations.QBittorrent{Client: client}}}
	for _, s := range services {
		if !s.enabled {
			continue
		}
		e := s.service.TestConnection(ctx, integrations.Instance{BaseURL: s.url, APIKey: keys[strings.ToLower(s.name)]})
		if e != nil {
			report.Checks = append(report.Checks, Check{s.name + " API", "fail", e.Error()})
		} else {
			report.Checks = append(report.Checks, Check{s.name + " API", "pass", "authenticated and reachable"})
		}
	}
	sort.Slice(report.Checks, func(i, j int) bool { return report.Checks[i].Name < report.Checks[j].Name })
	return report
}
func endpoint(port int) string { return fmt.Sprintf("http://127.0.0.1:%d", port) }
