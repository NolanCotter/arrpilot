package backup

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"time"

	"github.com/NolanCotter/arrpilot/internal/config"
	"github.com/NolanCotter/arrpilot/internal/secrets"
	"gopkg.in/yaml.v3"
)

// SupportInfo describes the data captured in a support bundle.
type SupportInfo struct {
	Version    string   `json:"version"`
	OS         string   `json:"os"`
	Arch       string   `json:"arch"`
	GoVersion  string   `json:"goVersion"`
	ExportedAt string   `json:"exportedAt"`
	Services   []string `json:"services"`
}

// CreateSupportBundle writes a redacted diagnostics archive (tar.gz) to
// destination. It includes the ArrPilot configuration with secrets redacted,
// the generated Compose file (which never contains secrets by design) and
// the transaction journal. Service config directories are NOT included
// because they hold API keys.
func CreateSupportBundle(c config.Config, destination, version string, scanJSON []byte) (SupportInfo, error) {
	info := SupportInfo{
		Version:    version,
		OS:         runtime.GOOS,
		Arch:       runtime.GOARCH,
		GoVersion:  runtime.Version(),
		ExportedAt: time.Now().UTC().Format(time.RFC3339),
	}
	for _, named := range c.EnabledServices() {
		info.Services = append(info.Services, named.ID)
	}
	embedded := map[string][]byte{}

	cfgBytes, err := yaml.Marshal(c)
	if err != nil {
		return SupportInfo{}, err
	}
	embedded["arrpilot.yaml"] = []byte(secrets.Redact(string(cfgBytes)))

	composePath := filepath.Join(c.Installation.Root, "compose", "compose.yaml")
	if b, err := os.ReadFile(composePath); err == nil {
		embedded["compose.yaml"] = []byte(secrets.Redact(string(b)))
	}
	transactionPath := filepath.Join(c.Installation.Root, "state", "transaction.json")
	if b, err := os.ReadFile(transactionPath); err == nil {
		embedded["transaction.json"] = []byte(secrets.Redact(string(b)))
	}
	if len(scanJSON) > 0 {
		embedded["scan.json"] = []byte(secrets.Redact(string(scanJSON)))
	}
	infoBytes, err := json.MarshalIndent(info, "", "  ")
	if err != nil {
		return SupportInfo{}, err
	}
	embedded["support.json"] = infoBytes

	names := make([]string, 0, len(embedded))
	for n := range embedded {
		names = append(names, n)
	}
	sort.Strings(names)

	var checksums string
	for _, n := range names {
		sum := sha256.Sum256(embedded[n])
		checksums += fmt.Sprintf("%s  %s\n", hex.EncodeToString(sum[:]), n)
	}
	embedded["SHA256SUMS"] = []byte(checksums)
	names = append(names, "SHA256SUMS")
	sort.Strings(names)

	if dir := filepath.Dir(destination); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0750); err != nil {
			return SupportInfo{}, err
		}
	}
	f, err := os.OpenFile(destination, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return SupportInfo{}, err
	}
	defer f.Close()
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	for _, name := range names {
		data := embedded[name]
		hdr := &tar.Header{Name: name, Mode: 0600, Size: int64(len(data))}
		if err := tw.WriteHeader(hdr); err != nil {
			return SupportInfo{}, err
		}
		if _, err := io.Copy(tw, bytes.NewReader(data)); err != nil {
			return SupportInfo{}, err
		}
	}
	if err := tw.Close(); err != nil {
		return SupportInfo{}, err
	}
	if err := gz.Close(); err != nil {
		return SupportInfo{}, err
	}
	return info, nil
}
