package integrations

import (
	"encoding/xml"
	"fmt"
	"github.com/NolanCotter/arrpilot/internal/config"
	"os"
	"path/filepath"
	"strings"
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
