package secrets

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

const mask = "********"

var assignments = regexp.MustCompile(`(?i)(api[_-]?key|password|passwd|token|cookie|authorization)\s*[=:]\s*([^\s,;]+)`)
var jsonSecret = regexp.MustCompile(`(?i)("(?:api[_-]?key|password|passwd|token|cookie)"\s*:\s*")([^"]*)(")`)
var bearer = regexp.MustCompile(`(?i)\bBearer\s+\S+`)
var sensitiveParams = map[string]bool{
	"apikey": true, "api_key": true, "token": true, "password": true, "x-api-key": true, "x-plex-token": true,
}

// Redact removes credential values from free-form text (logs, errors,
// support bundles). It handles key=value/key: value assignments, JSON
// string fields, Bearer tokens and credential query parameters.
func Redact(value string) string {
	value = bearer.ReplaceAllString(value, "Bearer "+mask)
	value = assignments.ReplaceAllString(value, "$1="+mask)
	value = jsonSecret.ReplaceAllString(value, "${1}"+mask+"${3}")
	return value
}

// RedactURL strips credential query parameters from a single URL.
func RedactURL(raw string) string {
	u, e := url.Parse(raw)
	if e != nil {
		return Redact(raw)
	}
	q := u.Query()
	changed := false
	for key := range q {
		if sensitiveParams[strings.ToLower(key)] {
			q.Set(key, mask)
			changed = true
		}
	}
	if !changed {
		return raw
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// RedactMap returns a redacted copy of a nested string map/slice structure
// rendered as text, for support bundles and diagnostics.
func RedactMap(v any) string {
	return Redact(fmt.Sprintf("%v", v))
}

func Mask(value string) string {
	if len(value) < 7 {
		return mask
	}
	return value[:4] + "************************" + value[len(value)-2:]
}
