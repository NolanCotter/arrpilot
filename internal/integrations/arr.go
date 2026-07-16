package integrations

import (
	"context"
	"fmt"
	"net/http"
	"strings"
)

type ArrService struct {
	Name   string
	Client Client
}
type schema struct {
	Implementation string  `json:"implementation"`
	ConfigContract string  `json:"configContract"`
	Fields         []field `json:"fields"`
}
type field struct {
	Name  string `json:"name"`
	Value any    `json:"value"`
}

func (a ArrService) ID() string          { return a.Name }
func (a ArrService) DisplayName() string { return a.Name }
func (a ArrService) TestConnection(ctx context.Context, i Instance) error {
	resp, e := a.Client.request(ctx, http.MethodGet, i.BaseURL+"/api/v3/system/status", i.APIKey, nil)
	if e != nil {
		return e
	}
	return requireOK(resp, a.Name)
}
func (a ArrService) ConfigureDownloadClient(ctx context.Context, i, qbit Instance, user, password, category string) error {
	var definitions []schema
	if e := a.Client.getJSON(ctx, i.BaseURL+"/api/v3/downloadclient/schema", i.APIKey, &definitions); e != nil {
		return fmt.Errorf("load %s download-client schema: %w", a.Name, e)
	}
	var selected *schema
	for n := range definitions {
		if strings.EqualFold(definitions[n].Implementation, "QBittorrent") {
			selected = &definitions[n]
			break
		}
	}
	if selected == nil {
		return fmt.Errorf("%s does not support this qBittorrent integration version", a.Name)
	}
	values := map[string]any{"host": qbit.BaseURL, "username": user, "password": password, "category": category}
	for n := range selected.Fields {
		if value, ok := values[strings.ToLower(selected.Fields[n].Name)]; ok {
			selected.Fields[n].Value = value
		}
	}
	payload := map[string]any{"enable": true, "protocol": "torrent", "priority": 1, "name": "qBittorrent (ArrPilot)", "implementation": selected.Implementation, "configContract": selected.ConfigContract, "fields": selected.Fields}
	return a.Client.postJSON(ctx, i.BaseURL+"/api/v3/downloadclient", i.APIKey, payload)
}
func (a ArrService) AddRootFolder(ctx context.Context, i Instance, path string) error {
	return a.Client.postJSON(ctx, i.BaseURL+"/api/v3/rootfolder", i.APIKey, map[string]string{"path": path})
}
