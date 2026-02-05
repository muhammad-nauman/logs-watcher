package analyze

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"sort"
	"strings"
	"time"

	"logs-watcher/internal/ingest"
)

var (
	reTimestamp = regexp.MustCompile(`\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:\d{2})?`)
	reBracketTS = regexp.MustCompile(`\[\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}\]`)
	reUUID      = regexp.MustCompile(`[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}`)
	reHex       = regexp.MustCompile(`0x[a-f0-9]+`)
	reNumber    = regexp.MustCompile(`\b\d+\b`)
	reIP        = regexp.MustCompile(`\b\d{1,3}(?:\.\d{1,3}){3}\b`)
	reSpaces    = regexp.MustCompile(`\s+`)
)

// FingerprintEvents creates a stable fingerprint from log content.
// It normalizes volatile tokens and hashes the top lines.
func FingerprintEvents(events []ingest.Event, windowMinutes int) string {
	if len(events) == 0 {
		return ""
	}
	lines := make([]string, 0, len(events))
	for _, e := range events {
		line := normalizeLine(e.Message)
		if line == "" {
			continue
		}
		if len(line) > 500 {
			line = line[:500]
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return ""
	}
	sort.Strings(lines)
	if len(lines) > 200 {
		lines = lines[:200]
	}
	window := time.Duration(windowMinutes) * time.Minute
	buf := strings.Join(lines, "\n") + "\nwindow=" + window.String()
	h := sha256.Sum256([]byte(buf))
	return hex.EncodeToString(h[:])
}

func normalizeLine(s string) string {
	s = strings.ToLower(s)
	s = reBracketTS.ReplaceAllString(s, "")
	s = reTimestamp.ReplaceAllString(s, "")
	s = reUUID.ReplaceAllString(s, "{uuid}")
	s = reHex.ReplaceAllString(s, "{hex}")
	s = reIP.ReplaceAllString(s, "{ip}")
	s = reNumber.ReplaceAllString(s, "{n}")
	s = reSpaces.ReplaceAllString(s, " ")
	s = strings.TrimSpace(s)
	return s
}
