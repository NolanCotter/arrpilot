package secrets

import (
	"strings"
	"testing"
)

func TestRedact(t *testing.T) {
	got := Redact("api_key=very-secret password: no")
	if strings.Contains(got, "very-secret") || strings.Contains(got, "no") {
		t.Fatal(got)
	}
}
