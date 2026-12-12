package deploy

import (
	"crypto/pbkdf2"
	"crypto/sha512"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestQBittorrentPasswordHashFormat(t *testing.T) {
	hash, err := QBittorrentPasswordHash("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(hash, ":")
	if len(parts) != 2 {
		t.Fatalf("hash=%q", hash)
	}
	salt, err := base64.StdEncoding.DecodeString(parts[0])
	if err != nil || len(salt) != 16 {
		t.Fatalf("salt len=%d err=%v", len(salt), err)
	}
	want, err := base64.StdEncoding.DecodeString(parts[1])
	if err != nil || len(want) != 64 {
		t.Fatalf("key len=%d err=%v", len(want), err)
	}
	got, err := pbkdf2.Key(sha512.New, "correct horse battery staple", salt, 100000, 64)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatal("derived key does not match PBKDF2-HMAC-SHA512/100000")
	}
	// Salts are random per call.
	other, _ := QBittorrentPasswordHash("correct horse battery staple")
	if other == hash {
		t.Fatal("hashes identical across calls; salt is not random")
	}
}

func TestEnsureQBittorrentPasswordConfig(t *testing.T) {
	root := t.TempDir()
	conf := filepath.Join(root, "config", "qbittorrent", "qBittorrent", "qBittorrent.conf")

	if err := EnsureQBittorrentPasswordConfig(root, "first-password"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(conf)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "[WebUI]") || !strings.Contains(string(b), "Password_PBKDF2=\"@ByteArray(") {
		t.Fatalf("conf=%q", b)
	}
	first := string(b)

	// Existing hash wins: a different password must not overwrite it.
	if err := EnsureQBittorrentPasswordConfig(root, "second-password"); err != nil {
		t.Fatal(err)
	}
	b2, _ := os.ReadFile(conf)
	if string(b2) != first {
		t.Fatalf("existing hash overwritten:\n%s\nvs\n%s", b2, first)
	}

	// Existing config without a password line gains one under [WebUI],
	// preserving other content.
	root2 := t.TempDir()
	conf2dir := filepath.Join(root2, "config", "qbittorrent", "qBittorrent")
	if err := os.MkdirAll(conf2dir, 0750); err != nil {
		t.Fatal(err)
	}
	seed := "[WebUI]\nAddress=*\n\n[BitTorrent]\nSession\\Port=6881\n"
	if err := os.WriteFile(filepath.Join(conf2dir, "qBittorrent.conf"), []byte(seed), 0600); err != nil {
		t.Fatal(err)
	}
	if err := EnsureQBittorrentPasswordConfig(root2, "pw123456"); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(conf2dir, "qBittorrent.conf"))
	s := string(got)
	if !strings.Contains(s, "Password_PBKDF2=") || !strings.Contains(s, "Session\\Port=6881") {
		t.Fatalf("merged conf=%q", s)
	}
	if strings.Index(s, "[WebUI]") > strings.Index(s, "Password_PBKDF2=") {
		t.Fatalf("password line not inside WebUI section:\n%s", s)
	}
}
