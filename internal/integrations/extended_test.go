package integrations

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestArrDownloadClientSplitsHostAndPort(t *testing.T) {
	var posted map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v3/downloadclient/schema":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[{"implementation":"QBittorrent","configContract":"QBittorrentSettings","fields":[{"name":"host","value":""},{"name":"port","value":0},{"name":"useSsl","value":false},{"name":"username","value":""},{"name":"password","value":""},{"name":"category","value":""}]}]`))
		case "/api/v3/downloadclient":
			body, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(body, &posted)
			w.WriteHeader(201)
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	a := ArrService{Name: "Sonarr", Client: NewClient()}
	qbit := Instance{BaseURL: "http://qbittorrent:8080"}
	if e := a.ConfigureDownloadClient(context.Background(), Instance{BaseURL: srv.URL, APIKey: "k"}, qbit, "admin", "pw", "sonarr"); e != nil {
		t.Fatal(e)
	}
	fields, _ := posted["fields"].([]any)
	byName := map[string]any{}
	for _, f := range fields {
		m, _ := f.(map[string]any)
		byName[m["name"].(string)] = m["value"]
	}
	if byName["host"] != "qbittorrent" || byName["port"] != float64(8080) || byName["category"] != "sonarr" {
		t.Fatalf("unexpected fields: %v", byName)
	}
}

func TestLidarrUsesAPIv1(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.WriteHeader(200)
	}))
	defer srv.Close()
	l := ArrService{Name: "Lidarr", Client: NewClient(), APIVersion: "v1"}
	if e := l.TestConnection(context.Background(), Instance{BaseURL: srv.URL, APIKey: "k"}); e != nil {
		t.Fatal(e)
	}
	if gotPath != "/api/v1/system/status" {
		t.Fatalf("expected /api/v1/system/status, got %s", gotPath)
	}
}

func TestSABnzbdConnectionParsesVersion(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("mode") != "version" || r.URL.Query().Get("apikey") != "secret" {
			w.WriteHeader(403)
			return
		}
		_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><sabnzbd><version>4.0.0</version></sabnzbd>`))
	}))
	defer srv.Close()
	s := SABnzbd{Client: NewClient()}
	if e := s.TestConnection(context.Background(), Instance{BaseURL: srv.URL, APIKey: "secret"}); e != nil {
		t.Fatal(e)
	}
	if e := s.TestConnection(context.Background(), Instance{BaseURL: srv.URL, APIKey: "wrong"}); e == nil {
		t.Fatal("expected failure for wrong api key")
	}
}

func TestSABnzbdConnectionParsesJSONVersion(t *testing.T) {
	// SABnzbd 5.x answers mode=version with JSON, not XML.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("mode") != "version" || r.URL.Query().Get("apikey") != "secret" {
			w.WriteHeader(403)
			return
		}
		_, _ = w.Write([]byte(`{"version":"5.1.3"}`))
	}))
	defer srv.Close()
	s := SABnzbd{Client: NewClient()}
	if e := s.TestConnection(context.Background(), Instance{BaseURL: srv.URL, APIKey: "secret"}); e != nil {
		t.Fatalf("JSON version response rejected: %v", e)
	}
}

func TestJellyfinLibraryCreation(t *testing.T) {
	var posted map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Emby-Token") != "tok" {
			w.WriteHeader(401)
			return
		}
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &posted)
		w.WriteHeader(204)
	}))
	defer srv.Close()
	j := Jellyfin{Client: NewClient()}
	inst := Instance{BaseURL: srv.URL, APIKey: "tok"}
	if e := j.AddLibraryFolder(context.Background(), inst, "TV", "tvshows", []string{"/data/media/tv"}); e != nil {
		t.Fatal(e)
	}
	if posted["name"] != "TV" || posted["collectionType"] != "tvshows" {
		t.Fatalf("unexpected payload: %v", posted)
	}
}

func TestPlexSectionCreation(t *testing.T) {
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		w.WriteHeader(201)
	}))
	defer srv.Close()
	p := Plex{Client: NewClient()}
	inst := Instance{BaseURL: srv.URL, APIKey: "tok"}
	if e := p.CreateLibrarySection(context.Background(), inst, "Movies", "movie", "/data/media/movies"); e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(gotQuery, "type=movie") || !strings.Contains(gotQuery, "name=Movies") {
		t.Fatalf("unexpected query: %s", gotQuery)
	}
}

func TestSeerrAddSonarrPayload(t *testing.T) {
	var posted map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/settings/sonarr" {
			w.WriteHeader(404)
			return
		}
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &posted)
		w.WriteHeader(200)
	}))
	defer srv.Close()
	s := Seerr{Client: NewClient()}
	err := s.AddSonarr(context.Background(), Instance{BaseURL: srv.URL}, ArrServer{Hostname: "sonarr", Port: 8989, APIKey: "k"})
	if err != nil {
		t.Fatal(err)
	}
	if posted["hostname"] != "sonarr" || posted["apiKey"] != "k" || posted["active"] != true {
		t.Fatalf("unexpected payload: %v", posted)
	}
}

func TestBazarrConfigureSendsAPIKey(t *testing.T) {
	var form string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		form = string(b)
		w.WriteHeader(200)
	}))
	defer srv.Close()
	b := Bazarr{Client: NewClient()}
	if e := b.ConfigureArr(context.Background(), Instance{BaseURL: srv.URL}, "sonarr", "http://sonarr:8989", "k1"); e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(form, "sonarr_apikey=k1") {
		t.Fatalf("unexpected form: %s", form)
	}
}

func TestGluetunDialProbe(t *testing.T) {
	ok := Gluetun{Dial: func(network, addr string) (net.Conn, error) {
		if addr != "gluetun:8888" {
			t.Fatalf("unexpected addr %s", addr)
		}
		s1, s2 := net.Pipe()
		_ = s2.Close()
		return s1, nil
	}}
	if e := ok.TestConnection(context.Background(), Instance{BaseURL: "http://gluetun:8888"}); e != nil {
		t.Fatal(e)
	}
	bad := Gluetun{Dial: func(network, addr string) (net.Conn, error) { return nil, errors.New("refused") }}
	if e := bad.TestConnection(context.Background(), Instance{BaseURL: "http://gluetun"}); e == nil {
		t.Fatal("expected dial failure")
	}
}

func TestDashboardProbesAcceptAnyHTTPResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(404) }))
	defer srv.Close()
	for _, svc := range []Service{Requestrr{Client: NewClient()}, Configarr{Client: NewClient()}, Homarr{Client: NewClient()}, Caddy{Client: NewClient()}} {
		if e := svc.TestConnection(context.Background(), Instance{BaseURL: srv.URL}); e != nil {
			t.Fatalf("%s: %v", svc.DisplayName(), e)
		}
	}
}

func TestFactoryBuildsEveryCatalogService(t *testing.T) {
	for _, id := range []string{"sonarr", "radarr", "prowlarr", "qbittorrent", "jellyfin", "seerr", "bazarr", "lidarr", "sabnzbd", "plex", "emby", "requestrr", "configarr", "gluetun", "caddy", "homarr"} {
		svc := ForService(id, NewClient())
		if svc.ID() == "" || svc.DisplayName() == "" {
			t.Fatalf("service %s has empty identity", id)
		}
	}
}

func TestSafeURLRedactsAPIKey(t *testing.T) {
	got := safeURL("http://x/api?apikey=supersecret&mode=version")
	if strings.Contains(got, "supersecret") {
		t.Fatalf("leaked key: %s", got)
	}
}
