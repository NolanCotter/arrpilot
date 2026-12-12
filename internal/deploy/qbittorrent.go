package deploy

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha512"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// QBittorrentPasswordHash renders a qBittorrent WebUI password hash in
// the on-disk format: PBKDF2-HMAC-SHA512, 100000 iterations, 16-byte
// random salt, 64-byte derived key, written to qBittorrent.conf as
// Password_PBKDF2="@ByteArray(<salt b64>:<hash b64>)".
func QBittorrentPasswordHash(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := pbkdf2.Key(sha512.New, password, salt, 100000, 64)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(salt) + ":" + base64.StdEncoding.EncodeToString(key), nil
}

// EnsureQBittorrentPasswordConfig pre-seeds the WebUI password hash so
// the operator-supplied password works on a fresh install (current
// qBittorrent images otherwise generate a temporary password that is
// only printed to the container log). It never overwrites an existing
// Password_PBKDF2 entry: if the operator changed the password in the
// WebUI, that change wins.
func EnsureQBittorrentPasswordConfig(root, password string) error {
	if password == "" {
		return nil
	}
	path := filepath.Join(root, "config", "qbittorrent", "qBittorrent", "qBittorrent.conf")
	hash, err := QBittorrentPasswordHash(password)
	if err != nil {
		return fmt.Errorf("hash qBittorrent password: %w", err)
	}
	line := fmt.Sprintf("Password_PBKDF2=\"@ByteArray(%s)\"", hash)

	existing, err := os.ReadFile(path)
	if err == nil && strings.Contains(string(existing), "Password_PBKDF2=") {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0750); err != nil {
		return err
	}
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	var content string
	if len(existing) == 0 {
		content = "[WebUI]\n" + line + "\n"
	} else {
		text := string(existing)
		if idx := strings.Index(text, "[WebUI]"); idx >= 0 {
			end := idx + len("[WebUI]")
			content = text[:end] + "\n" + line + text[end:]
		} else {
			content = text + "\n[WebUI]\n" + line + "\n"
		}
	}
	return atomicWrite(path, []byte(content), 0600)
}
