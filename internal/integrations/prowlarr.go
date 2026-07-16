package integrations

import (
	"context"
	"fmt"
	"net/http"
	"strings"
)

type Prowlarr struct{ Client Client }

func (Prowlarr) ID() string          { return "prowlarr" }
func (Prowlarr) DisplayName() string { return "Prowlarr" }
func (p Prowlarr) TestConnection(ctx context.Context, i Instance) error {
	resp, e := p.Client.request(ctx, http.MethodGet, i.BaseURL+"/api/v1/system/status", i.APIKey, nil)
	if e != nil {
		return e
	}
	return requireOK(resp, "Prowlarr")
}
func (p Prowlarr) AddApplication(ctx context.Context, i Instance, name, implementation, baseURL, key string) error {
	var definitions []schema
	if e := p.Client.getJSON(ctx, i.BaseURL+"/api/v1/applications/schema", i.APIKey, &definitions); e != nil {
		return fmt.Errorf("load Prowlarr application schema: %w", e)
	}
	var selected *schema
	for n := range definitions {
		if strings.EqualFold(definitions[n].Implementation, implementation) {
			selected = &definitions[n]
			break
		}
	}
	if selected == nil {
		return fmt.Errorf("Prowlarr does not support %s on this version", implementation)
	}
	values := map[string]any{"prowlarrurl": i.BaseURL, "baseurl": baseURL, "apikey": key}
	for n := range selected.Fields {
		if value, ok := values[strings.ToLower(selected.Fields[n].Name)]; ok {
			selected.Fields[n].Value = value
		}
	}
	payload := map[string]any{"name": name, "syncLevel": "fullSync", "implementation": selected.Implementation, "configContract": selected.ConfigContract, "fields": selected.Fields}
	return p.Client.postJSON(ctx, i.BaseURL+"/api/v1/applications", i.APIKey, payload)
}
