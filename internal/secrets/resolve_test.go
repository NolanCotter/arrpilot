package secrets

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func fakeSecretTool(t *testing.T, secret string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fake secret-tool is a shell script")
	}
	dir := t.TempDir()
	script := "#!/bin/sh\nprintf '%s\\n' \"" + secret + "\"\n"
	if err := os.WriteFile(filepath.Join(dir, "secret-tool"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
}

func TestResolveEnvAndFile(t *testing.T) {
	t.Setenv("ARRPILOT_TEST_TOKEN", "env-secret")
	got, err := Resolve("env:ARRPILOT_TEST_TOKEN")
	if err != nil || got != "env-secret" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := Resolve("env:ARRPILOT_TEST_MISSING"); err == nil {
		t.Fatal("expected missing-env error")
	}
	if _, err := Resolve("bogus:x"); err == nil || !strings.Contains(err.Error(), "unsupported") {
		t.Fatalf("got %v", err)
	}

	dir := t.TempDir()
	good := filepath.Join(dir, "token")
	if err := os.WriteFile(good, []byte("file-secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err = Resolve("file:" + good)
	if err != nil || got != "file-secret" {
		t.Fatalf("got %q, %v", got, err)
	}
	if runtime.GOOS != "windows" {
		loose := filepath.Join(dir, "loose")
		if err := os.WriteFile(loose, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := Resolve("file:" + loose); err == nil || !strings.Contains(err.Error(), "insecure permissions") {
			t.Fatalf("expected insecure-permissions error, got %v", err)
		}
	}
}

func TestResolveKeyring(t *testing.T) {
	fakeSecretTool(t, "keyring-secret")
	got, err := Resolve("keyring:arrpilot-sonarr-api-key")
	if err != nil || got != "keyring-secret" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestLookupEnvPrecedenceAndKeyringFallback(t *testing.T) {
	fakeSecretTool(t, "from-keyring")
	// Env unset: keyring is consulted.
	if got := Lookup("ARRPILOT_TEST_LOOKUP", "arrpilot-jellyfin-api-key"); got != "from-keyring" {
		t.Fatalf("keyring fallback = %q", got)
	}
	// Env set: wins over keyring.
	t.Setenv("ARRPILOT_TEST_LOOKUP", "from-env")
	if got := Lookup("ARRPILOT_TEST_LOOKUP", "arrpilot-jellyfin-api-key"); got != "from-env" {
		t.Fatalf("env precedence = %q", got)
	}
	// Neither source: empty, no error (callers treat as unconfigured).
	t.Setenv("PATH", t.TempDir())
	t.Setenv("ARRPILOT_TEST_LOOKUP", "")
	if got := Lookup("ARRPILOT_TEST_LOOKUP", "arrpilot-jellyfin-api-key"); got != "" {
		t.Fatalf("expected empty, got %q", got)
	}
}
