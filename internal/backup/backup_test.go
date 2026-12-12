package backup

import (
	"archive/tar"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NolanCotter/arrpilot/internal/config"
)

func testConfig(t *testing.T) config.Config {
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
	sonarr := filepath.Join(root, "config", "sonarr")
	if err := os.MkdirAll(sonarr, 0750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sonarr, "config.xml"), []byte("<Config><ApiKey>synthetic-key</ApiKey></Config>"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sonarr, "ignored.log"), []byte("noise"), 0600); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestCreateAndVerifyBackup(t *testing.T) {
	c := testConfig(t)
	dest := filepath.Join(t.TempDir(), "backup1")
	m, err := Create(c, dest)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range m.Files {
		if e.Path == filepath.Join("config", "sonarr", "config.xml") {
			found = true
		}
		if strings.HasSuffix(e.Path, ".log") {
			t.Fatalf("log file must be excluded: %s", e.Path)
		}
	}
	if !found {
		t.Fatalf("config.xml missing from manifest: %+v", m.Files)
	}
	if err := Verify(dest); err != nil {
		t.Fatal(err)
	}
}

func TestVerifyDetectsTampering(t *testing.T) {
	c := testConfig(t)
	dest := filepath.Join(t.TempDir(), "backup1")
	if _, err := Create(c, dest); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(dest, ArchiveName)
	f, err := os.OpenFile(archive, os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	stat, _ := f.Stat()
	_, _ = f.WriteAt([]byte{0xFF}, stat.Size()/2)
	_ = f.Close()
	if err := Verify(dest); err == nil {
		t.Fatal("expected tampered archive to fail verification")
	}
}

func TestRestoreRoundTrip(t *testing.T) {
	src := testConfig(t)
	dest := filepath.Join(t.TempDir(), "backup1")
	if _, err := Create(src, dest); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "install")
	if err := Restore(dest, target, RestoreOptions{}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(target, "config", "sonarr", "config.xml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "synthetic-key") {
		t.Fatalf("restored content wrong: %s", b)
	}
	// Second restore without Force must refuse.
	if err := Restore(dest, target, RestoreOptions{}); err == nil {
		t.Fatal("expected refusal to overwrite")
	}
	if err := Restore(dest, target, RestoreOptions{Force: true}); err != nil {
		t.Fatal(err)
	}
}

func TestEncryptedExportRoundTrip(t *testing.T) {
	src := testConfig(t)
	exportPath := filepath.Join(t.TempDir(), "export.arrpilot")
	if _, err := ExportEncrypted(src, exportPath, "correct horse battery"); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(exportPath)
	if strings.Contains(string(raw), "synthetic-key") {
		t.Fatal("plaintext secret leaked into encrypted export")
	}
	target := filepath.Join(t.TempDir(), "install")
	if err := ImportEncrypted(exportPath, "correct horse battery", target, RestoreOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(target, "config", "sonarr", "config.xml")); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(t.TempDir(), "install2")
	if err := ImportEncrypted(exportPath, "wrong passphrase", other, RestoreOptions{}); err == nil {
		t.Fatal("expected wrong passphrase to fail")
	}
}

func TestShortPassphraseRejected(t *testing.T) {
	if _, err := ExportEncrypted(testConfig(t), filepath.Join(t.TempDir(), "x"), "short"); err == nil {
		t.Fatal("expected short passphrase rejection")
	}
}

func TestSupportBundleIsRedacted(t *testing.T) {
	c := testConfig(t)
	dest := filepath.Join(t.TempDir(), "support.tar.gz")
	if _, err := CreateSupportBundle(c, dest, "0.2.0", []byte(`{"note":"ok"}`)); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(dest)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(gz)
	found := map[string]string{}
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(tr)
		found[hdr.Name] = string(b)
	}
	for name, body := range found {
		if strings.Contains(body, "synthetic-key") {
			t.Fatalf("secret leaked into support bundle file %s", name)
		}
	}
	if _, ok := found["SHA256SUMS"]; !ok {
		t.Fatal("missing SHA256SUMS")
	}
	if _, ok := found["support.json"]; !ok {
		t.Fatal("missing support.json")
	}
}

func TestRestoreRejectsUnsafeTargets(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"../data", "/tmp/file", "config/../data", "config\\file", "."} {
		if _, err := safeJoin(root, name); err == nil {
			t.Errorf("accepted %q", name)
		}
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(root, "config")); err != nil {
		t.Skip(err)
	}
	if _, err := safeJoin(root, "config/sonarr/config.xml"); err == nil {
		t.Error("accepted symlink")
	}
}

func TestCreatePreservesExistingDirectories(t *testing.T) {
	c := testConfig(t)
	dest := filepath.Join(t.TempDir(), "backup")
	marker := dest + ".tmp"
	if err := os.WriteFile(marker, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Create(c, dest); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(marker); err != nil || string(b) != "keep" {
		t.Fatal("changed unrelated temporary file")
	}
	if _, err := Create(c, t.TempDir()); err == nil {
		t.Fatal("accepted existing destination")
	}
}
