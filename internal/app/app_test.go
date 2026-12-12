package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/NolanCotter/arrpilot/internal/config"
	"github.com/NolanCotter/arrpilot/internal/transaction"
)

type recordingRunner struct {
	calls [][]string
	fn    func(args []string)
}

func (r *recordingRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	full := append([]string{name}, args...)
	r.calls = append(r.calls, full)
	if r.fn != nil {
		r.fn(full)
	}
	return []byte("ok"), nil
}

func testConfigIn(t *testing.T) config.Config {
	t.Helper()
	root := t.TempDir()
	c := config.Default()
	c.Installation.Root = root
	c.Paths.Data = filepath.Join(root, "data")
	c.Paths.Downloads = filepath.Join(root, "data", "torrents")
	c.Paths.Incomplete = filepath.Join(root, "data", "torrents", "incomplete")
	c.Paths.Movies = filepath.Join(root, "data", "media", "movies")
	c.Paths.Television = filepath.Join(root, "data", "media", "tv")
	c.Paths.Music = filepath.Join(root, "data", "media", "music")
	c.Paths.Backups = filepath.Join(root, "data", "backups")
	// Only qBittorrent+Sonarr to keep the mock surface small.
	c.Services.Radarr.Enabled = false
	c.Services.Prowlarr.Enabled = false
	return c
}

func TestRepairRegeneratesAndVerifiesWithMocks(t *testing.T) {
	c := testConfigIn(t)

	// Mock Sonarr + qBittorrent APIs on ephemeral ports.
	sonarr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/system/status"):
			w.WriteHeader(200)
		case strings.HasSuffix(r.URL.Path, "/downloadclient/schema"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[{"implementation":"QBittorrent","configContract":"QBittorrentSettings","fields":[{"name":"host","value":""},{"name":"port","value":0},{"name":"username","value":""},{"name":"password","value":""},{"name":"category","value":""}]}]`))
		default:
			w.WriteHeader(201)
		}
	}))
	defer sonarr.Close()
	qbit := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/auth/login") {
			_, _ = w.Write([]byte("Ok."))
			return
		}
		w.WriteHeader(200)
	}))
	defer qbit.Close()
	sonarrPort := portOf(t, sonarr.URL)
	qbitPort := portOf(t, qbit.URL)
	c.Services.Sonarr.Port = sonarrPort
	c.Services.QBittorrent.Port = qbitPort

	runner := &recordingRunner{fn: func(args []string) {
		joined := strings.Join(args, " ")
		if strings.Contains(joined, "up -d") {
			// Simulate the service writing its API key config on startup.
			dir := filepath.Join(c.Installation.Root, "config", "sonarr")
			_ = os.MkdirAll(dir, 0750)
			_ = os.WriteFile(filepath.Join(dir, "config.xml"), []byte("<Config><ApiKey>mockkey</ApiKey></Config>"), 0600)
		}
	}}
	t.Setenv("ARRPILOT_QBIT_PASSWORD", "mock-password")

	// Remove the generated tree so Repair proves it recreates everything.
	report, err := RepairWithRunner(context.Background(), c, runner)
	if err != nil {
		t.Fatalf("repair failed: %v (report %+v)", err, report)
	}
	if report.Failed() {
		t.Fatalf("repair report failed: %+v", report.Checks)
	}
	if _, err := os.Stat(filepath.Join(c.Installation.Root, "compose", "compose.yaml")); err != nil {
		t.Fatalf("compose not regenerated: %v", err)
	}
	j, err := transaction.Load(c.Installation.Root)
	if err != nil {
		t.Fatal(err)
	}
	if j.Status != "complete" {
		t.Fatalf("journal status = %s", j.Status)
	}
}

func TestUpdateDryRunListsImages(t *testing.T) {
	c := testConfigIn(t)
	report, err := UpdateWithRunner(context.Background(), c, true, &recordingRunner{})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Checks) == 0 {
		t.Fatal("expected per-service update checks")
	}
	for _, ch := range report.Checks {
		if !strings.Contains(ch.Detail, "would pull") {
			t.Fatalf("dry-run detail wrong: %s", ch.Detail)
		}
	}
}

func TestUninstallRemovesOnlyGeneratedFiles(t *testing.T) {
	c := testConfigIn(t)
	if err := os.MkdirAll(filepath.Join(c.Installation.Root, "compose"), 0750); err != nil {
		t.Fatal(err)
	}
	gen := filepath.Join(c.Installation.Root, "compose", "compose.yaml")
	keep := filepath.Join(c.Installation.Root, "data", "keep.txt")
	if err := os.MkdirAll(filepath.Dir(keep), 0750); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(gen, []byte("generated"), 0600)
	_ = os.WriteFile(keep, []byte("precious"), 0600)
	j := transaction.New(filepath.Dir(gen), gen, []string{gen})
	if err := transaction.Save(c.Installation.Root, j); err != nil {
		t.Fatal(err)
	}
	if err := UninstallWithRunner(context.Background(), c, false, &recordingRunner{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(gen); !os.IsNotExist(err) {
		t.Fatal("generated file should be removed")
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatalf("user data must survive uninstall: %v", err)
	}
}

func portOf(t *testing.T, raw string) int {
	t.Helper()
	idx := strings.LastIndex(raw, ":")
	if idx < 0 {
		t.Fatalf("no port in %s", raw)
	}
	p, err := strconv.Atoi(raw[idx+1:])
	if err != nil {
		t.Fatal(err)
	}
	return p
}
