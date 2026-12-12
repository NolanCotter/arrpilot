package integrations

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLoginQBittorrentSendsHostHeader(t *testing.T) {
	var gotHost, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHost = r.Host
		gotPath = r.URL.Path
		if err := r.ParseForm(); err != nil {
			t.Error(err)
		}
		if r.Form.Get("username") != "admin" || r.Form.Get("password") != "pw123456" {
			t.Errorf("form=%v", r.Form)
		}
		_, _ = w.Write([]byte("Ok."))
	}))
	defer srv.Close()

	session, err := LoginQBittorrent(context.Background(), srv.URL, "admin", "pw123456", "127.0.0.1:8080")
	if err != nil {
		t.Fatal(err)
	}
	if gotHost != "127.0.0.1:8080" || gotPath != "/api/v2/auth/login" {
		t.Fatalf("host=%q path=%q", gotHost, gotPath)
	}
	if session.HostHeader != "127.0.0.1:8080" {
		t.Fatalf("session host header=%q", session.HostHeader)
	}
}

func TestQBittorrentTestConnectionLogsInWithAPIKey(t *testing.T) {
	var loginHost string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v2/auth/login":
			loginHost = r.Host
			_, _ = w.Write([]byte("Ok."))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	q := QBittorrent{Client: NewClient()}
	inst := Instance{ID: "qbittorrent", BaseURL: srv.URL, APIKey: "pw123456", HostHeader: "127.0.0.1:8080"}
	if err := q.TestConnection(context.Background(), inst); err != nil {
		t.Fatalf("TestConnection with password: %v", err)
	}
	if loginHost != "127.0.0.1:8080" {
		t.Fatalf("login host=%q", loginHost)
	}
	if !strings.Contains(loginHost, "8080") {
		t.Fatalf("unexpected login host %q", loginHost)
	}
}
