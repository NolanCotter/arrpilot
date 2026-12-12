package backup

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/NolanCotter/arrpilot/internal/config"
)

// Encrypted export format:
//
//	"ARRPILOT1\n" | salt(16) | iterations(uint32 BE) | nonce(12) | AES-256-GCM(ciphertext)
//
// The plaintext is a verified backup directory copied into an in-memory tar
// stream (archive member "<name>.tar.gz" plus manifest), so ImportEncrypted
// can run the same Verify/Restore pipeline after decryption.

const exportMagic = "ARRPILOT1\n"
const pbkdf2Iterations = 210_000

func pbkdf2SHA256(password []byte, salt []byte, iterations, keyLen int) []byte {
	var dk []byte
	for block := 1; len(dk) < keyLen; block++ {
		mac := hmac.New(sha256.New, password)
		mac.Write(salt)
		var blockNum [4]byte
		binary.BigEndian.PutUint32(blockNum[:], uint32(block))
		mac.Write(blockNum[:])
		u := mac.Sum(nil)
		t := make([]byte, len(u))
		copy(t, u)
		for i := 1; i < iterations; i++ {
			mac = hmac.New(sha256.New, password)
			mac.Write(u)
			u = mac.Sum(nil)
			for j := range t {
				t[j] ^= u[j]
			}
		}
		dk = append(dk, t...)
	}
	return dk[:keyLen]
}

func deriveKey(passphrase string, salt []byte, iterations int) ([]byte, error) {
	if len(passphrase) < 8 {
		return nil, fmt.Errorf("backup passphrase must be at least 8 characters")
	}
	return pbkdf2SHA256([]byte(passphrase), salt, iterations, 32), nil
}

func encryptBytes(plaintext []byte, passphrase string) ([]byte, error) {
	salt := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return nil, err
	}
	key, err := deriveKey(passphrase, salt, pbkdf2Iterations)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	out := bytes.NewBuffer(nil)
	out.WriteString(exportMagic)
	out.Write(salt)
	var it [4]byte
	binary.BigEndian.PutUint32(it[:], pbkdf2Iterations)
	out.Write(it[:])
	out.Write(nonce)
	out.Write(gcm.Seal(nil, nonce, plaintext, nil))
	return out.Bytes(), nil
}

func decryptBytes(data []byte, passphrase string) ([]byte, error) {
	if len(data) < len(exportMagic)+16+4+12 {
		return nil, fmt.Errorf("not an ArrPilot encrypted export (too short)")
	}
	if string(data[:len(exportMagic)]) != exportMagic {
		return nil, fmt.Errorf("not an ArrPilot encrypted export (bad header)")
	}
	rest := data[len(exportMagic):]
	salt := rest[:16]
	iterations := int(binary.BigEndian.Uint32(rest[16:20]))
	if iterations < 1 || iterations > 10_000_000 {
		return nil, fmt.Errorf("corrupt encrypted export (bad iteration count)")
	}
	nonce := rest[20:32]
	key, err := deriveKey(passphrase, salt, iterations)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	plain, err := gcm.Open(nil, nonce, rest[32:], nil)
	if err != nil {
		return nil, fmt.Errorf("decryption failed (wrong passphrase or corrupt file): %w", err)
	}
	return plain, nil
}

// ExportEncrypted creates a verified backup of the installation and writes
// it AES-256-GCM-encrypted to destination.
func ExportEncrypted(c config.Config, destination, passphrase string) (Manifest, error) {
	tmpDir, err := os.MkdirTemp("", "arrpilot-export-")
	if err != nil {
		return Manifest{}, err
	}
	defer os.RemoveAll(tmpDir)
	manifest, err := Create(c, tmpDir)
	if err != nil {
		return Manifest{}, err
	}
	archiveBytes, err := os.ReadFile(filepath.Join(tmpDir, ArchiveName))
	if err != nil {
		return Manifest{}, err
	}
	manifestBytes, err := os.ReadFile(filepath.Join(tmpDir, ManifestName))
	if err != nil {
		return Manifest{}, err
	}
	plain := bytes.NewBuffer(nil)
	plain.Write(manifestBytes)
	plain.Write([]byte{0})
	plain.Write(archiveBytes)
	encrypted, err := encryptBytes(plain.Bytes(), passphrase)
	if err != nil {
		return Manifest{}, err
	}
	if dir := filepath.Dir(destination); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0750); err != nil {
			return Manifest{}, err
		}
	}
	if err := os.WriteFile(destination, encrypted, 0600); err != nil {
		return Manifest{}, err
	}
	return manifest, nil
}

// ImportEncrypted decrypts an export, verifies the embedded backup and
// (unless DryRun) restores it under targetRoot.
func ImportEncrypted(source, passphrase, targetRoot string, opts RestoreOptions) error {
	data, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	plain, err := decryptBytes(data, passphrase)
	if err != nil {
		return err
	}
	sep := bytes.IndexByte(plain, 0)
	if sep < 0 {
		return fmt.Errorf("corrupt encrypted export (no payload separator)")
	}
	manifestBytes, archiveBytes := plain[:sep], plain[sep+1:]
	tmpDir, err := os.MkdirTemp("", "arrpilot-import-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)
	if err := os.WriteFile(filepath.Join(tmpDir, ManifestName), manifestBytes, 0600); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(tmpDir, ArchiveName), archiveBytes, 0600); err != nil {
		return err
	}
	return Restore(tmpDir, targetRoot, opts)
}
