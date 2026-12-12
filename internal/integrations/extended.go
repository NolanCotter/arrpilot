package integrations

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// --- SABnzbd (usenet download client) ---

type SABnzbd struct{ Client Client }

func (SABnzbd) ID() string          { return "sabnzbd" }
func (SABnzbd) DisplayName() string { return "SABnzbd" }
func (s SABnzbd) TestConnection(ctx context.Context, i Instance) error {
	raw := sabURL(i, url.Values{"mode": {"version"}})
	resp, e := s.Client.requestWith(ctx, http.MethodGet, raw, nil, nil)
	if e != nil {
		return e
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("SABnzbd returned HTTP %d", resp.StatusCode)
	}
	body, _ := io.ReadAll(resp.Body)
	// SABnzbd ≤4 answers XML (<version>…</version>); SABnzbd 5 answers
	// JSON ({"version":"…"}). Accept either shape.
	var versionReply struct {
		Version string `json:"version"`
	}
	if json.Unmarshal(body, &versionReply) == nil && versionReply.Version != "" {
		return nil
	}
	if strings.Contains(string(body), "<version>") {
		return nil
	}
	return fmt.Errorf("SABnzbd returned an unexpected response (check the API key)")
}

func sabURL(i Instance, q url.Values) string {
	if i.APIKey != "" {
		q.Set("apikey", i.APIKey)
	}
	return strings.TrimRight(i.BaseURL, "/") + "/api?" + q.Encode()
}

// --- Seerr (request manager) ---

type Seerr struct{ Client Client }

func (Seerr) ID() string          { return "seerr" }
func (Seerr) DisplayName() string { return "Seerr" }
func (s Seerr) TestConnection(ctx context.Context, i Instance) error {
	resp, e := s.Client.request(ctx, http.MethodGet, strings.TrimRight(i.BaseURL, "/")+"/api/v1/status", i.APIKey, nil)
	if e != nil {
		return e
	}
	return requireOK(resp, "Seerr")
}

// ArrServer describes one *arr application as Seerr expects it.
type ArrServer struct {
	Hostname string
	Port     int
	UseSSL   bool
	APIKey   string
}

// AddSonarr registers a Sonarr server with Seerr.
func (s Seerr) AddSonarr(ctx context.Context, i Instance, srv ArrServer) error {
	payload := seerrServerPayload(srv)
	return s.Client.postJSONWith(ctx, strings.TrimRight(i.BaseURL, "/")+"/api/v1/settings/sonarr", seerrHeaders(i), payload)
}

// AddRadarr registers a Radarr server with Seerr.
func (s Seerr) AddRadarr(ctx context.Context, i Instance, srv ArrServer) error {
	payload := seerrServerPayload(srv)
	return s.Client.postJSONWith(ctx, strings.TrimRight(i.BaseURL, "/")+"/api/v1/settings/radarr", seerrHeaders(i), payload)
}

func seerrHeaders(i Instance) map[string]string {
	if i.APIKey != "" {
		return map[string]string{"X-Api-Key": i.APIKey}
	}
	return nil
}

func seerrServerPayload(srv ArrServer) map[string]any {
	return map[string]any{
		"hostname":       srv.Hostname,
		"port":           srv.Port,
		"useSsl":         srv.UseSSL,
		"apiKey":         srv.APIKey,
		"active":         true,
		"syncLibrary":    true,
		"preventSearch":  false,
		"activeLanguage": "en",
	}
}

// --- Bazarr (subtitles) ---

type Bazarr struct{ Client Client }

func (Bazarr) ID() string          { return "bazarr" }
func (Bazarr) DisplayName() string { return "Bazarr" }
func (b Bazarr) TestConnection(ctx context.Context, i Instance) error {
	q := url.Values{}
	if i.APIKey != "" {
		q.Set("apikey", i.APIKey)
	}
	raw := strings.TrimRight(i.BaseURL, "/") + "/api/sonarr/series"
	if len(q) > 0 {
		raw += "?" + q.Encode()
	}
	resp, e := b.Client.requestWith(ctx, http.MethodGet, raw, nil, nil)
	if e != nil {
		return e
	}
	return requireOK(resp, "Bazarr")
}

// ConfigureArr stores Sonarr/Radarr connection settings in Bazarr. The API
// key is sent as a form field and never logged by the client helpers.
func (b Bazarr) ConfigureArr(ctx context.Context, i Instance, app, baseURL, apiKey string) error {
	form := url.Values{
		app + "_url":    {baseURL},
		app + "_apikey": {apiKey},
	}
	resp, e := b.Client.requestWith(ctx, http.MethodPost, strings.TrimRight(i.BaseURL, "/")+"/api/settings", nil, form)
	if e != nil {
		return e
	}
	return requireOK(resp, "Bazarr")
}

// --- Requestrr / Configarr / Homarr / Caddy: reachability probes. ---

type Requestrr struct{ Client Client }

func (Requestrr) ID() string          { return "requestrr" }
func (Requestrr) DisplayName() string { return "Requestrr" }
func (r Requestrr) TestConnection(ctx context.Context, i Instance) error {
	return r.Client.reachable(ctx, strings.TrimRight(i.BaseURL, "/")+"/")
}

type Configarr struct{ Client Client }

func (Configarr) ID() string          { return "configarr" }
func (Configarr) DisplayName() string { return "Configarr" }
func (c Configarr) TestConnection(ctx context.Context, i Instance) error {
	return c.Client.reachable(ctx, strings.TrimRight(i.BaseURL, "/")+"/")
}

type Homarr struct{ Client Client }

func (Homarr) ID() string          { return "homarr" }
func (Homarr) DisplayName() string { return "Homarr" }
func (h Homarr) TestConnection(ctx context.Context, i Instance) error {
	return h.Client.reachable(ctx, strings.TrimRight(i.BaseURL, "/")+"/")
}

type Caddy struct{ Client Client }

func (Caddy) ID() string          { return "caddy" }
func (Caddy) DisplayName() string { return "Caddy" }
func (c Caddy) TestConnection(ctx context.Context, i Instance) error {
	return c.Client.reachable(ctx, strings.TrimRight(i.BaseURL, "/")+"/")
}

// --- Gluetun (VPN sidecar): probed over TCP. ---

type Gluetun struct {
	Client Client
	// Dial overrides the TCP dialer (used by tests and mocks).
	Dial func(network, addr string) (net.Conn, error)
}

func (Gluetun) ID() string          { return "gluetun" }
func (Gluetun) DisplayName() string { return "Gluetun" }
func (g Gluetun) TestConnection(ctx context.Context, i Instance) error {
	host, port, _ := splitEndpoint(i.BaseURL)
	if port == 0 {
		port = 8888
	}
	addr := net.JoinHostPort(host, fmt.Sprint(port))
	dial := g.Dial
	if dial == nil {
		d := &net.Dialer{Timeout: 3 * time.Second}
		dial = func(network, addr string) (net.Conn, error) { return d.DialContext(ctx, network, addr) }
	}
	conn, e := dial("tcp", addr)
	if e != nil {
		return fmt.Errorf("gluetun proxy port %s: %w", addr, e)
	}
	return conn.Close()
}

// ForService builds the integration adapter for a catalog service ID.
func ForService(id string, client Client) Service {
	switch id {
	case "sonarr":
		return ArrService{Name: "Sonarr", Client: client, APIVersion: "v3"}
	case "radarr":
		return ArrService{Name: "Radarr", Client: client, APIVersion: "v3"}
	case "lidarr":
		return ArrService{Name: "Lidarr", Client: client, APIVersion: "v1"}
	case "prowlarr":
		return Prowlarr{Client: client}
	case "qbittorrent":
		return QBittorrent{Client: client}
	case "jellyfin":
		return Jellyfin{Client: client}
	case "seerr":
		return Seerr{Client: client}
	case "bazarr":
		return Bazarr{Client: client}
	case "sabnzbd":
		return SABnzbd{Client: client}
	case "plex":
		return Plex{Client: client}
	case "emby":
		return Emby{Client: client}
	case "requestrr":
		return Requestrr{Client: client}
	case "configarr":
		return Configarr{Client: client}
	case "gluetun":
		return Gluetun{Client: client}
	case "caddy":
		return Caddy{Client: client}
	case "homarr":
		return Homarr{Client: client}
	default:
		return ArrService{Name: id, Client: client}
	}
}
