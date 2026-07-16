package integrations

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestArrConnectionAddsAPIKey(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != "key" {
			w.WriteHeader(401)
			return
		}
		w.WriteHeader(200)
	}))
	defer s.Close()
	a := ArrService{Name: "Sonarr", Client: NewClient()}
	if e := a.TestConnection(context.Background(), Instance{BaseURL: s.URL, APIKey: "key"}); e != nil {
		t.Fatal(e)
	}
}
func TestQbitConnectionRejectsUnauthorized(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(401) }))
	defer s.Close()
	if e := (QBittorrent{Client: NewClient()}).TestConnection(context.Background(), Instance{BaseURL: s.URL}); e == nil {
		t.Fatal("wanted auth error")
	}
}
