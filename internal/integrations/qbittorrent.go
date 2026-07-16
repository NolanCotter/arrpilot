package integrations

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
)

type QBittorrent struct{ Client Client }

func (QBittorrent) ID() string          { return "qbittorrent" }
func (QBittorrent) DisplayName() string { return "qBittorrent" }
func (q QBittorrent) TestConnection(ctx context.Context, i Instance) error {
	resp, e := q.Client.request(ctx, http.MethodGet, i.BaseURL+"/api/v2/app/version", "", nil)
	if e != nil {
		return e
	}
	return requireOK(resp, "qBittorrent")
}
func (q QBittorrent) CreateCategory(ctx context.Context, i Instance, name, path string) error {
	resp, e := q.Client.request(ctx, http.MethodPost, i.BaseURL+"/api/v2/torrents/createCategory", "", url.Values{"category": {name}, "savePath": {path}})
	if e != nil {
		return e
	}
	if resp.StatusCode == 409 {
		_ = resp.Body.Close()
		return nil
	}
	return requireOK(resp, "qBittorrent category")
}

type QBittorrentSession struct {
	BaseURL string
	HTTP    *http.Client
}

func LoginQBittorrent(ctx context.Context, baseURL, user, password string) (QBittorrentSession, error) {
	jar, e := cookiejar.New(nil)
	if e != nil {
		return QBittorrentSession{}, e
	}
	client := &http.Client{Jar: jar, Timeout: NewClient().HTTP.Timeout}
	form := url.Values{"username": {user}, "password": {password}}
	req, e := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/api/v2/auth/login", strings.NewReader(form.Encode()))
	if e != nil {
		return QBittorrentSession{}, e
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Referer", baseURL)
	resp, e := client.Do(req)
	if e != nil {
		return QBittorrentSession{}, e
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || strings.TrimSpace(string(body)) != "Ok." {
		return QBittorrentSession{}, fmt.Errorf("qBittorrent authentication failed (HTTP %d)", resp.StatusCode)
	}
	return QBittorrentSession{BaseURL: baseURL, HTTP: client}, nil
}
func (s QBittorrentSession) Instance() Instance {
	return Instance{ID: "qbittorrent", BaseURL: s.BaseURL}
}
func (s QBittorrentSession) Configure(ctx context.Context, categories map[string]string, incomplete string) error {
	pref := map[string]any{"temp_path_enabled": true, "temp_path": incomplete}
	encoded, e := json.Marshal(pref)
	if e != nil {
		return e
	}
	if e = s.post(ctx, "/api/v2/app/setPreferences", url.Values{"json": {string(encoded)}}); e != nil {
		return e
	}
	for category, path := range categories {
		if e = s.post(ctx, "/api/v2/torrents/createCategory", url.Values{"category": {category}, "savePath": {path}}); e != nil {
			return e
		}
	}
	return nil
}
func (s QBittorrentSession) post(ctx context.Context, path string, form url.Values) error {
	req, e := http.NewRequestWithContext(ctx, http.MethodPost, s.BaseURL+path, strings.NewReader(form.Encode()))
	if e != nil {
		return e
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Referer", s.BaseURL)
	resp, e := s.HTTP.Do(req)
	if e != nil {
		return e
	}
	if resp.StatusCode == 409 {
		_ = resp.Body.Close()
		return nil
	}
	return requireOK(resp, "qBittorrent")
}
