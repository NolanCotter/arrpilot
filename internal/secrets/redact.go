package secrets

import "regexp"

var assignments = regexp.MustCompile(`(?i)(api[_-]?key|password|token|cookie)\s*[=:]\s*([^\s,;]+)`)

func Redact(value string) string { return assignments.ReplaceAllString(value, "$1=********") }
func Mask(value string) string {
	if len(value) < 7 {
		return "********"
	}
	return value[:4] + "************************" + value[len(value)-2:]
}
