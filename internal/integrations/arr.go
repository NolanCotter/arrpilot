package integrations

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

type ArrService struct {
	Name       string
	Client     Client
	APIVersion string // "v3" for Sonarr/Radarr, "v1" for Lidarr; empty means v3.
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

func (a ArrService) version() string {
	if a.APIVersion == "" {
		return "v3"
	}
	return a.APIVersion
}
func (a ArrService) apiBase(i Instance) string {
	return fmt.Sprintf("%s/api/%s", strings.TrimRight(i.BaseURL, "/"), a.version())
}

func (a ArrService) ID() string          { return strings.ToLower(a.Name) }
func (a ArrService) DisplayName() string { return a.Name }
func (a ArrService) TestConnection(ctx context.Context, i Instance) error {
	resp, e := a.Client.request(ctx, http.MethodGet, a.apiBase(i)+"/system/status", i.APIKey, nil)
	if e != nil {
		return e
	}
	return requireOK(resp, a.Name)
}

// splitEndpoint breaks a base URL into the host/port/useSsl triple the *arr
// download-client schemas expect.
func splitEndpoint(raw string) (host string, port int, useSSL bool) {
	u, e := url.Parse(raw)
	if e != nil || u.Host == "" {
		return raw, 0, false
	}
	host = u.Hostname()
	useSSL = u.Scheme == "https"
	if p := u.Port(); p != "" {
		port, _ = strconv.Atoi(p)
	}
	return host, port, useSSL
}

func (a ArrService) findSchema(ctx context.Context, i Instance, implementation string) (*schema, error) {
	var definitions []schema
	if e := a.Client.getJSON(ctx, a.apiBase(i)+"/downloadclient/schema", i.APIKey, &definitions); e != nil {
		return nil, fmt.Errorf("load %s download-client schema: %w", a.Name, e)
	}
	for n := range definitions {
		if strings.EqualFold(definitions[n].Implementation, implementation) {
			return &definitions[n], nil
		}
	}
	return nil, fmt.Errorf("%s does not support a %s download client on this version", a.Name, implementation)
}

func applyValues(s *schema, values map[string]any) {
	for n := range s.Fields {
		if value, ok := values[strings.ToLower(s.Fields[n].Name)]; ok {
			s.Fields[n].Value = value
		}
	}
}

func (a ArrService) ConfigureDownloadClient(ctx context.Context, i, qbit Instance, user, password, category string) error {
	selected, e := a.findSchema(ctx, i, "QBittorrent")
	if e != nil {
		return e
	}
	host, port, useSSL := splitEndpoint(qbit.BaseURL)
	values := map[string]any{"host": host, "port": port, "usessl": useSSL, "username": user, "password": password, "category": category}
	applyValues(selected, values)
	payload := map[string]any{"enable": true, "protocol": "torrent", "priority": 1, "name": "qBittorrent (ArrPilot)", "implementation": selected.Implementation, "configContract": selected.ConfigContract, "fields": selected.Fields}
	return a.Client.postJSON(ctx, a.apiBase(i)+"/downloadclient", i.APIKey, payload)
}

// ConfigureSABnzbdClient registers a SABnzbd download client in this *arr app.
func (a ArrService) ConfigureSABnzbdClient(ctx context.Context, i, sab Instance, category string) error {
	selected, e := a.findSchema(ctx, i, "SABnzbd")
	if e != nil {
		return e
	}
	host, port, useSSL := splitEndpoint(sab.BaseURL)
	values := map[string]any{"host": host, "port": port, "usessl": useSSL, "apikey": sab.APIKey, "category": category}
	applyValues(selected, values)
	payload := map[string]any{"enable": true, "protocol": "usenet", "priority": 2, "name": "SABnzbd (ArrPilot)", "implementation": selected.Implementation, "configContract": selected.ConfigContract, "fields": selected.Fields}
	return a.Client.postJSON(ctx, a.apiBase(i)+"/downloadclient", i.APIKey, payload)
}

func (a ArrService) AddRootFolder(ctx context.Context, i Instance, path string) error {
	return a.Client.postJSON(ctx, a.apiBase(i)+"/rootfolder", i.APIKey, map[string]string{"path": path})
}
