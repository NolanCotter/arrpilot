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

type Instance struct{ ID, BaseURL, APIKey string }
type HealthIssue struct{ Service, Detail string }
type Service interface {
	ID() string
	DisplayName() string
	TestConnection(context.Context, Instance) error
}
type Client struct{ HTTP *http.Client }

func NewClient() Client { return Client{HTTP: &http.Client{Timeout: 10 * time.Second}} }
func (c Client) request(ctx context.Context, method, rawURL, key string, form url.Values) (*http.Response, error) {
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
	if key != "" {
		req.Header.Set("X-Api-Key", key)
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	return c.HTTP.Do(req)
}
func requireOK(resp *http.Response, service string) error {
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("%s returned HTTP %d", service, resp.StatusCode)
	}
	return nil
}
func (c Client) getJSON(ctx context.Context, rawURL, key string, target any) error {
	resp, e := c.request(ctx, http.MethodGet, rawURL, key, nil)
	if e != nil {
		return e
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("GET %s returned HTTP %d", rawURL, resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(target)
}
func (c Client) postJSON(ctx context.Context, rawURL, key string, payload any) error {
	body, e := json.Marshal(payload)
	if e != nil {
		return e
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, bytes.NewReader(body))
	if e != nil {
		return e
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Api-Key", key)
	resp, e := c.HTTP.Do(req)
	if e != nil {
		return e
	}
	return requireOK(resp, "API configuration")
}
