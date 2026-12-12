package validation

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/NolanCotter/arrpilot/internal/config"
)

func portOf(t *testing.T, raw string) int {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatal(err)
	}
	return port
}

func testConfigWithPort(port int) config.Config {
	c := config.Default()
	// Enable only caddy, pointed at the test server.
	c.Services = config.Services{
		Caddy: config.Service{Enabled: true, Port: port, Image: "caddy:latest"},
	}
	return c
}

func TestVerifyRetriesUntilServiceAnswers(t *testing.T) {
	oldTimeout, oldPoll := verifyTimeout, verifyPollInterval
	verifyTimeout, verifyPollInterval = 10*time.Second, time.Millisecond
	defer func() { verifyTimeout, verifyPollInterval = oldTimeout, oldPoll }()

	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) <= 2 {
			// Simulate a container whose listener is not up yet:
			// drop the connection without responding.
			hj, ok := w.(http.Hijacker)
			if !ok {
				t.Error("ResponseWriter is not a Hijacker")
				return
			}
			conn, _, err := hj.Hijack()
			if err == nil {
				_ = conn.Close()
			}
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	c := testConfigWithPort(portOf(t, srv.URL))
	report := Verify(context.Background(), c, nil)
	if report.Failed() {
		t.Fatalf("expected eventual pass, got %+v", report.Checks)
	}
	if hits.Load() < 3 {
		t.Fatalf("expected retries, hits=%d", hits.Load())
	}
}

func TestVerifyFailsAfterTimeout(t *testing.T) {
	oldTimeout, oldPoll := verifyTimeout, verifyPollInterval
	verifyTimeout, verifyPollInterval = 30*time.Millisecond, time.Millisecond
	defer func() { verifyTimeout, verifyPollInterval = oldTimeout, oldPoll }()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hj, _ := w.(http.Hijacker)
		if hj != nil {
			conn, _, err := hj.Hijack()
			if err == nil {
				_ = conn.Close()
			}
		}
	}))
	defer srv.Close()

	c := testConfigWithPort(portOf(t, srv.URL))
	start := time.Now()
	report := Verify(context.Background(), c, nil)
	if !report.Failed() {
		t.Fatalf("expected failure after timeout, got %+v", report.Checks)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("verify took too long: %v", elapsed)
	}
}
