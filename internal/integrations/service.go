package integrations

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Instance struct {
	ID, BaseURL, APIKey string
	// HostHeader, when set, overrides the HTTP Host header. qBittorrent
	// validates that the Host port matches its listening port, so
	// probes through a mapped host port must present the internal one.
	HostHeader string
}
type HealthIssue struct{ Service, Detail string }
type Service interface {
	ID() string
	DisplayName() string
	TestConnection(context.Context, Instance) error
}
type Client struct{ HTTP *http.Client }

func NewClient() Client { return Client{HTTP: &http.Client{Timeout: 10 * time.Second}} }

func (c Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return NewClient().HTTP
}

func (c Client) request(ctx context.Context, method, rawURL, key string, form url.Values) (*http.Response, error) {
	headers := map[string]string{}
	if key != "" {
		headers["X-Api-Key"] = key
	}
	return c.requestWith(ctx, method, rawURL, headers, form)
}

func (c Client) requestWith(ctx context.Context, method, rawURL string, headers map[string]string, form url.Values) (*http.Response, error) {
	var body *strings.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	} else {
		body = strings.NewReader("")
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil {
		return nil, err
	}
	for k, v := range headers {
		if v != "" {
			req.Header.Set(k, v)
		}
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	return c.httpClient().Do(req)
}

func requireOK(resp *http.Response, service string) error {
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("%s returned HTTP %d", service, resp.StatusCode)
	}
	return nil
}

// reachable reports whether any HTTP response (including 404) came back,
// which proves a service without a useful health endpoint is listening.
func (c Client) reachable(ctx context.Context, rawURL string) error {
	resp, e := c.requestWith(ctx, http.MethodGet, rawURL, nil, nil)
	if e != nil {
		return e
	}
	defer resp.Body.Close()
	return nil
}

func (c Client) getJSON(ctx context.Context, rawURL, key string, target any) error {
	return c.getJSONWith(ctx, rawURL, map[string]string{"X-Api-Key": key}, target)
}

func (c Client) getJSONWith(ctx context.Context, rawURL string, headers map[string]string, target any) error {
	resp, e := c.requestWith(ctx, http.MethodGet, rawURL, headers, nil)
	if e != nil {
		return e
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("GET %s returned HTTP %d", safeURL(rawURL), resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(target)
}

func (c Client) postJSON(ctx context.Context, rawURL, key string, payload any) error {
	return c.postJSONWith(ctx, rawURL, map[string]string{"X-Api-Key": key}, payload)
}

func (c Client) postJSONWith(ctx context.Context, rawURL string, headers map[string]string, payload any) error {
	body, e := json.Marshal(payload)
	if e != nil {
		return e
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, bytes.NewReader(body))
	if e != nil {
		return e
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		if v != "" {
			req.Header.Set(k, v)
		}
	}
	resp, e := c.httpClient().Do(req)
	if e != nil {
		return e
	}
	return requireOK(resp, "API configuration")
}

// safeURL redacts credential-bearing query parameters so URLs stay safe to
// include in errors and logs.
func safeURL(raw string) string {
	u, e := url.Parse(raw)
	if e != nil {
		return raw
	}
	q := u.Query()
	for key := range q {
		lk := strings.ToLower(key)
		if lk == "apikey" || lk == "api_key" || lk == "token" || lk == "x-apikey" {
			q.Set(key, "********")
		}
	}
	u.RawQuery = q.Encode()
	return u.String()
}
