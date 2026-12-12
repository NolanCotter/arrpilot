package integrations

import (
	"bufio"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/NolanCotter/arrpilot/internal/config"
)

type arrConfig struct {
	APIKey string `xml:"ApiKey"`
}

func DiscoverArrAPIKey(c config.Config, service string) (string, error) {
	path := filepath.Join(c.Installation.Root, "config", service, "config.xml")
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read %s API configuration: %w", service, err)
	}
	var decoded arrConfig
	if err := xml.Unmarshal(data, &decoded); err != nil {
		return "", fmt.Errorf("parse %s API configuration: %w", service, err)
	}
	if strings.TrimSpace(decoded.APIKey) == "" {
		return "", fmt.Errorf("%s API key not present yet", service)
	}
	return decoded.APIKey, nil
}

// DiscoverSABnzbdAPIKey reads api_key from SABnzbd's sabnzbd.ini. The file is
// an ini-style document; we only need the single api_key entry and never log
// other settings.
func DiscoverSABnzbdAPIKey(c config.Config) (string, error) {
	path := filepath.Join(c.Installation.Root, "config", "sabnzbd", "sabnzbd.ini")
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("read SABnzbd API configuration: %w", err)
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if idx := strings.Index(line, "="); idx > 0 {
			key := strings.TrimSpace(strings.ToLower(line[:idx]))
			if key == "api_key" {
				v := strings.Trim(strings.TrimSpace(line[idx+1:]), `"'`)
				if v != "" {
					return v, nil
				}
			}
		}
	}
	if e := scanner.Err(); e != nil {
		return "", e
	}
	return "", fmt.Errorf("SABnzbd API key not present yet")
}
