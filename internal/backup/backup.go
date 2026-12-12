// Package backup creates verified application-config backups, encrypted
// exports, restores and redacted support bundles. Backups contain service
// configuration only (never media or download payloads) and every file is
// checksummed in a manifest that Restore verifies before writing anything.
package backup

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/NolanCotter/arrpilot/internal/config"
)

// Manifest describes one verified backup directory.
type Manifest struct {
	Version    int       `json:"version"`
	CreatedAt  time.Time `json:"createdAt"`
	Services   []string  `json:"services"`
	Archive    string    `json:"archive"`
	Files      []Entry   `json:"files"`
	TotalBytes int64     `json:"totalBytes"`
}

// Entry is one archived file with its SHA-256 checksum.
type Entry struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

const ManifestName = "manifest.json"
const ArchiveName = "arrpilot-backup.tar.gz"

// Sources returns the host paths a backup captures for this configuration:
// every enabled service's config directory, the generated Compose project
// and ArrPilot's own transaction state. Missing directories are skipped.
func Sources(c config.Config) []string {
	var out []string
	for _, named := range c.EnabledServices() {
		if named.ID == "gluetun" {
			continue
		}
		out = append(out, filepath.Join(c.Installation.Root, "config", named.ID))
	}
	out = append(out, filepath.Join(c.Installation.Root, "compose"))
	out = append(out, filepath.Join(c.Installation.Root, "state"))
	return out
}

func excluded(rel string) bool {
	base := filepath.Base(rel)
	if strings.HasSuffix(base, ".log") || strings.HasSuffix(base, ".tmp") {
		return true
	}
	for _, part := range strings.Split(rel, string(os.PathSeparator)) {
		switch part {
		case "logs", "tmp", "cache", "Backup":
			return true
		}
	}
	return false
}

type collectedFile struct {
	archivePath string // name inside the tar
	hostPath    string
}

// collect walks the sources deterministically (sorted archive paths).
func collect(c config.Config) ([]collectedFile, error) {
	var files []collectedFile
	for _, src := range Sources(c) {
		info, err := os.Lstat(src)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("refusing symbolic link: %s", src)
		}
		if !info.IsDir() {
			rel, e := filepath.Rel(c.Installation.Root, src)
			if e != nil {
				rel = filepath.Base(src)
			}
			files = append(files, collectedFile{archivePath: rel, hostPath: src})
			continue
		}
		// Archive paths are relative to the installation root so Restore
		// can extract them back under a (possibly different) root.
		parent := c.Installation.Root
		err = filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !d.Type().IsRegular() {
				return nil
			}
			rel, e := filepath.Rel(parent, path)
			if e != nil {
				return e
			}
			if excluded(rel) {
				return nil
			}
			files = append(files, collectedFile{archivePath: rel, hostPath: path})
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].archivePath < files[j].archivePath })
	return files, nil
}

// Create writes a verified backup into destination (which must not already
// contain a manifest) and returns its manifest.
func Create(c config.Config, destination string) (Manifest, error) {
	if _, err := os.Stat(filepath.Join(destination, ManifestName)); err == nil {
		return Manifest{}, fmt.Errorf("backup destination %s already contains a manifest; choose a new directory", destination)
	}
	files, err := collect(c)
	if err != nil {
		return Manifest{}, err
	}
	if len(files) == 0 {
		return Manifest{}, fmt.Errorf("no application configuration found to back up under %s", c.Installation.Root)
	}
	if err := os.MkdirAll(destination, 0750); err != nil {
		return Manifest{}, err
	}
	tmp := destination + ".tmp"
	_ = os.RemoveAll(tmp)
	if err := os.MkdirAll(tmp, 0750); err != nil {
		return Manifest{}, err
	}
	defer os.RemoveAll(tmp)
	manifest, err := writeArchive(c, files, filepath.Join(tmp, ArchiveName))
	if err != nil {
		return Manifest{}, err
	}
	b, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return Manifest{}, err
	}
	if err := os.WriteFile(filepath.Join(tmp, ManifestName), b, 0600); err != nil {
		return Manifest{}, err
	}
	if err := os.Rename(tmp, destination); err != nil {
		return Manifest{}, fmt.Errorf("finalize backup: %w", err)
	}
	return manifest, nil
}

func writeArchive(c config.Config, files []collectedFile, archivePath string) (Manifest, error) {
	f, err := os.OpenFile(archivePath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return Manifest{}, err
	}
	defer f.Close()
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	manifest := Manifest{Version: 1, CreatedAt: time.Now().UTC(), Archive: ArchiveName}
	for _, named := range c.EnabledServices() {
		manifest.Services = append(manifest.Services, named.ID)
	}
	for _, cf := range files {
		info, err := os.Stat(cf.hostPath)
		if err != nil {
			return Manifest{}, err
		}
		hdr := &tar.Header{Name: filepath.ToSlash(cf.archivePath), Mode: 0600, Size: info.Size()}
		if err := tw.WriteHeader(hdr); err != nil {
			return Manifest{}, err
		}
		src, err := os.Open(cf.hostPath)
		if err != nil {
			return Manifest{}, err
		}
		h := sha256.New()
		_, err = io.Copy(io.MultiWriter(tw, h), src)
		_ = src.Close()
		if err != nil {
			return Manifest{}, err
		}
		manifest.Files = append(manifest.Files, Entry{Path: filepath.ToSlash(cf.archivePath), Size: info.Size(), SHA256: hex.EncodeToString(h.Sum(nil))})
		manifest.TotalBytes += info.Size()
	}
	if err := tw.Close(); err != nil {
		return Manifest{}, err
	}
	if err := gz.Close(); err != nil {
		return Manifest{}, err
	}
	return manifest, f.Close()
}

// LoadManifest reads and parses a backup manifest.
func LoadManifest(dir string) (Manifest, error) {
	b, err := os.ReadFile(filepath.Join(dir, ManifestName))
	if err != nil {
		return Manifest{}, err
	}
	var m Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return Manifest{}, fmt.Errorf("parse manifest: %w", err)
	}
	if m.Version != 1 || (m.Archive != "" && m.Archive != ArchiveName) {
		return Manifest{}, fmt.Errorf("unknown backup format")
	}
	return m, nil
}

// Verify recomputes every checksum in the archive against the manifest.
func Verify(dir string) error {
	m, err := LoadManifest(dir)
	if err != nil {
		return err
	}
	archivePath := filepath.Join(dir, m.Archive)
	if m.Archive == "" {
		archivePath = filepath.Join(dir, ArchiveName)
	}
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	want := map[string]Entry{}
	for _, e := range m.Files {
		if _, duplicate := want[e.Path]; duplicate || !fs.ValidPath(e.Path) ||
			strings.ContainsAny(e.Path, "\\:") || e.Path == "." {
			return fmt.Errorf("invalid manifest entry %q", e.Path)
		}
		want[e.Path] = e
	}
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		entry, ok := want[hdr.Name]
		if !ok || hdr.Typeflag != tar.TypeReg {
			return fmt.Errorf("archive contains unexpected file %q", hdr.Name)
		}
		h := sha256.New()
		if _, err := io.Copy(h, tr); err != nil {
			return err
		}
		if got := hex.EncodeToString(h.Sum(nil)); got != entry.SHA256 {
			return fmt.Errorf("checksum mismatch for %s", hdr.Name)
		}
		delete(want, hdr.Name)
	}
	if len(want) > 0 {
		names := []string{}
		for name := range want {
			names = append(names, name)
		}
		sort.Strings(names)
		return fmt.Errorf("archive is missing files: %s", strings.Join(names, ", "))
	}
	return nil
}

// RestoreOptions controls Restore.
type RestoreOptions struct {
	Force  bool // overwrite existing files
	DryRun bool // verify and report only
}

// Restore verifies a backup and extracts it under targetRoot (the
// installation root). It refuses to overwrite existing files unless Force.
func Restore(dir, targetRoot string, opts RestoreOptions) error {
	if err := Verify(dir); err != nil {
		return fmt.Errorf("backup verification failed: %w", err)
	}
	m, err := LoadManifest(dir)
	if err != nil {
		return err
	}
	// Check the full restore plan before creating any files.
	for _, e := range m.Files {
		dest, err := safeJoin(targetRoot, e.Path)
		if err != nil {
			return err
		}
		if info, err := os.Lstat(dest); err == nil {
			if !info.Mode().IsRegular() || !opts.Force {
				return fmt.Errorf("%s already exists (use --force for regular files)", dest)
			}
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	if opts.DryRun {
		return nil
	}
	if err := os.MkdirAll(targetRoot, 0750); err != nil {
		return err
	}
	root, err := os.OpenRoot(targetRoot)
	if err != nil {
		return err
	}
	defer root.Close()
	archivePath := filepath.Join(dir, m.Archive)
	if m.Archive == "" {
		archivePath = filepath.Join(dir, ArchiveName)
	}
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if _, err := safeJoin(targetRoot, hdr.Name); err != nil {
			return err
		}
		parent := ""
		parts := strings.Split(hdr.Name, "/")
		for _, part := range parts[:len(parts)-1] {
			parent = filepath.Join(parent, part)
			if err := root.Mkdir(parent, 0750); err != nil && !os.IsExist(err) {
				return err
			}
		}
		flags := os.O_CREATE | os.O_WRONLY | os.O_EXCL
		if opts.Force {
			flags = os.O_CREATE | os.O_WRONLY | os.O_TRUNC
		}
		out, err := root.OpenFile(filepath.FromSlash(hdr.Name), flags, 0600)
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, tr); err != nil {
			_ = out.Close()
			return err
		}
		if err := out.Close(); err != nil {
			return err
		}
	}
	return nil
}

func safeJoin(root, name string) (string, error) {
	if !fs.ValidPath(name) || !filepath.IsLocal(name) || name == "." || strings.ContainsAny(name, "\\:") {
		return "", fmt.Errorf("unsafe archive path %q", name)
	}
	dest := root
	for _, component := range strings.Split(name, "/") {
		dest = filepath.Join(dest, component)
		info, err := os.Lstat(dest)
		if err == nil && info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("restore target contains a symbolic link: %s", dest)
		}
		if err != nil && !os.IsNotExist(err) {
			return "", err
		}
	}
	return dest, nil
}
