package integrations

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// --- Jellyfin and Emby share the Emby-compatible HTTP API. ---

type Jellyfin struct{ Client Client }

func (Jellyfin) ID() string          { return "jellyfin" }
func (Jellyfin) DisplayName() string { return "Jellyfin" }
func (j Jellyfin) TestConnection(ctx context.Context, i Instance) error {
	return embyStyleStatus(ctx, j.Client, i, "Jellyfin")
}

// AddLibraryFolder creates a virtual folder (library) pointing at host paths.
func (j Jellyfin) AddLibraryFolder(ctx context.Context, i Instance, name, collectionType string, paths []string) error {
	return addEmbyLibrary(ctx, j.Client, i, name, collectionType, paths)
}

type Emby struct{ Client Client }

func (Emby) ID() string          { return "emby" }
func (Emby) DisplayName() string { return "Emby" }
func (e Emby) TestConnection(ctx context.Context, i Instance) error {
	return embyStyleStatus(ctx, e.Client, i, "Emby")
}

func (e Emby) AddLibraryFolder(ctx context.Context, i Instance, name, collectionType string, paths []string) error {
	return addEmbyLibrary(ctx, e.Client, i, name, collectionType, paths)
}

func embyStyleStatus(ctx context.Context, cl Client, i Instance, name string) error {
	base := strings.TrimRight(i.BaseURL, "/")
	if i.APIKey != "" {
		resp, e := cl.requestWith(ctx, http.MethodGet, base+"/System/Info", map[string]string{"X-Emby-Token": i.APIKey}, nil)
		if e != nil {
			return e
		}
		return requireOK(resp, name)
	}
	resp, e := cl.requestWith(ctx, http.MethodGet, base+"/System/Info/Public", nil, nil)
	if e != nil {
		return e
	}
	return requireOK(resp, name)
}

func addEmbyLibrary(ctx context.Context, cl Client, i Instance, name, collectionType string, paths []string) error {
	payload := map[string]any{
		"name":           name,
		"collectionType": collectionType,
		"refreshLibrary": true,
		"paths":          paths,
	}
	return cl.postJSONWith(ctx, strings.TrimRight(i.BaseURL, "/")+"/Library/VirtualFolders", map[string]string{"X-Emby-Token": i.APIKey}, payload)
}

// --- Plex ---

type Plex struct{ Client Client }

func (Plex) ID() string          { return "plex" }
func (Plex) DisplayName() string { return "Plex" }
func (p Plex) TestConnection(ctx context.Context, i Instance) error {
	resp, e := p.Client.requestWith(ctx, http.MethodGet, strings.TrimRight(i.BaseURL, "/")+"/identity", map[string]string{"X-Plex-Token": i.APIKey}, nil)
	if e != nil {
		return e
	}
	return requireOK(resp, "Plex")
}

// CreateLibrarySection adds a library section (type "movie" or "show"). The
// Plex API takes these as query parameters rather than a JSON body.
func (p Plex) CreateLibrarySection(ctx context.Context, i Instance, name, sectionType, path string) error {
	q := url.Values{
		"name":     {name},
		"type":     {sectionType},
		"location": {path},
	}
	raw := strings.TrimRight(i.BaseURL, "/") + "/library/sections?" + q.Encode()
	resp, e := p.Client.requestWith(ctx, http.MethodPost, raw, map[string]string{"X-Plex-Token": i.APIKey}, nil)
	if e != nil {
		return fmt.Errorf("create Plex section: %w", e)
	}
	return requireOK(resp, "Plex")
}
