package secrets

import (
	"strings"
	"testing"
)

func TestRedactJSONAndBearer(t *testing.T) {
	in := `{"apiKey":"abc12345","note":"ok"} Authorization: Bearer xyzsecret Cookie: session=zzz`
	got := Redact(in)
	for _, secret := range []string{"abc12345", "xyzsecret", "session=zzz"} {
		if strings.Contains(got, secret) {
			t.Fatalf("leaked %q in %q", secret, got)
		}
	}
	if !strings.Contains(got, `"note":"ok"`) {
		t.Fatalf("non-secret content changed: %q", got)
	}
}

func TestRedactURLParams(t *testing.T) {
	got := RedactURL("http://127.0.0.1:8081/api?apikey=topsecret&mode=version")
	if strings.Contains(got, "topsecret") || !strings.Contains(got, "mode=version") {
		t.Fatalf("unexpected: %s", got)
	}
}

func TestMaskShortValuesFullyHidden(t *testing.T) {
	if Mask("abc") != "********" {
		t.Fatal("short value must be fully masked")
	}
}
