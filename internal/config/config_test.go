package config

import "testing"

func TestDefaultConfigIsValid(t *testing.T) {
	if err := Default().Validate(); err != nil {
		t.Fatal(err)
	}
}
func TestDuplicatePortsRejected(t *testing.T) {
	c := Default()
	c.Services.Radarr.Port = c.Services.Sonarr.Port
	if err := c.Validate(); err == nil {
		t.Fatal("expected duplicate port validation error")
	}
}
func TestDownloadsCannotOverlapLibrary(t *testing.T) {
	c := Default()
	c.Paths.Movies = c.Paths.Downloads
	if err := c.Validate(); err == nil {
		t.Fatal("expected path overlap error")
	}
}
