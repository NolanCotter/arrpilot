package secrets

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// Secret references supported by Resolve:
//
//	env:NAME       environment variable NAME
//	file:/path     private file contents (mode 0600 or stricter on Unix)
//	keyring:NAME   secret-tool lookup service arrpilot key NAME
//	               (GNOME Keyring / KWallet via libsecret)
func Resolve(ref string) (string, error) {
	switch {
	case strings.HasPrefix(ref, "env:"):
		v := os.Getenv(strings.TrimPrefix(ref, "env:"))
		if v == "" {
			return "", fmt.Errorf("secret not found: %s", ref)
		}
		return v, nil
	case strings.HasPrefix(ref, "file:"):
		return resolveFile(strings.TrimPrefix(ref, "file:"))
	case strings.HasPrefix(ref, "keyring:"):
		return resolveKeyring(strings.TrimPrefix(ref, "keyring:"))
	}
	return "", fmt.Errorf("unsupported secret reference %q; use env:NAME, file:/path, or keyring:NAME", ref)
}

func resolveFile(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("secret file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("secret file %s is not a regular file", path)
	}
	if runtime.GOOS != "windows" {
		if perm := info.Mode().Perm(); perm&0o077 != 0 {
			return "", fmt.Errorf("secret file %s has insecure permissions %04o; use mode 0600 or stricter", path, perm)
		}
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("secret file: %w", err)
	}
	v := strings.TrimRight(string(b), "\r\n")
	if v == "" {
		return "", fmt.Errorf("secret file %s is empty", path)
	}
	return v, nil
}

// lookPath is indirected for tests.
var lookPath = exec.LookPath

func resolveKeyring(name string) (string, error) {
	if name == "" {
		return "", fmt.Errorf("keyring secret name is empty")
	}
	path, err := lookPath("secret-tool")
	if err != nil {
		return "", fmt.Errorf("keyring: secret-tool not found in PATH (install libsecret): %w", err)
	}
	out, err := exec.Command(path, "lookup", "service", "arrpilot", "key", name).Output()
	if err != nil {
		return "", fmt.Errorf("keyring lookup for %q failed: %w", name, err)
	}
	v := strings.TrimRight(string(out), "\r\n")
	if v == "" {
		return "", fmt.Errorf("keyring secret %q is empty", name)
	}
	return v, nil
}

// Lookup returns the secret from the environment variable envName if
// set, otherwise from the OS keyring under keyringName. It is the
// best-effort wiring used for service tokens: a missing secret-tool
// or keyring entry yields "" (callers treat the token as unconfigured,
// same as an unset environment variable).
func Lookup(envName, keyringName string) string {
	if v := strings.TrimSpace(os.Getenv(envName)); v != "" {
		return v
	}
	if keyringName == "" {
		return ""
	}
	v, err := resolveKeyring(keyringName)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(v)
}
