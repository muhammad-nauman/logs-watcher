package analyze

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"logs-watcher/internal/config"
	"logs-watcher/internal/ingest"
)

type skipError struct {
	reason string
}

func (e skipError) Error() string { return e.reason }

func ErrSkip(reason string) error { return skipError{reason: reason} }

func IsSkip(err error) bool {
	var se skipError
	return errors.As(err, &se)
}

func PrepareForLLM(events []ingest.Event, rules config.RulesConfig, cfg config.AnalyzeConfig) ([]ingest.Event, string, bool, string) {
	if len(events) == 0 {
		return nil, "", true, "no events"
	}

	maxTokens := cfg.MaxInputTokens
	if maxTokens <= 0 {
		maxTokens = defaultMaxInputTokens
	}
	maxLines := cfg.MaxLines
	if maxLines <= 0 {
		maxLines = defaultMaxLines
	}
	enableGating := cfg.EnableGating

	summary := localSummary(events, rules)
	if enableGating {
		if shouldSkip(events, rules) {
			return nil, summary, true, "gated: no anomalies detected"
		}
	}

	selected := sampleEvents(events, rules, maxLines, maxTokens)
	if len(selected) == 0 {
		return nil, summary, true, "no events after sampling"
	}
	return selected, summary, false, ""
}

func shouldSkip(events []ingest.Event, rules config.RulesConfig) bool {
	if len(events) == 0 {
		return true
	}
	var errCount int
	var keywordHits int
	for _, e := range events {
		lvl := inferLevel(e.Message)
		if lvl == "error" || lvl == "fatal" || lvl == "panic" {
			errCount++
		}
		if hasKeywords(e.Message, rules.Keywords) {
			keywordHits++
		}
	}
	errorRate := float64(errCount) / float64(len(events))
	if errorRate >= rules.MinErrorRate && rules.MinErrorRate > 0 {
		return false
	}
	if keywordHits > 0 {
		return false
	}
	return true
}

func sampleEvents(events []ingest.Event, rules config.RulesConfig, maxLines, maxTokens int) []ingest.Event {
	type scored struct {
		e      ingest.Event
		score  float64
		tokens int
	}
	if maxLines <= 0 {
		maxLines = defaultMaxLines
	}
	if maxTokens <= 0 {
		maxTokens = defaultMaxInputTokens
	}

	now := time.Now()
	list := make([]scored, 0, len(events))
	for _, e := range events {
		line := formatLine(e)
		tokens := estimateTokens(line)
		s := scoreEvent(e, rules, now)
		list = append(list, scored{e: e, score: s, tokens: tokens})
	}

	sort.Slice(list, func(i, j int) bool {
		if list[i].score == list[j].score {
			return list[i].e.Timestamp.After(list[j].e.Timestamp)
		}
		return list[i].score > list[j].score
	})

	var selected []ingest.Event
	var usedTokens int
	for _, it := range list {
		if len(selected) >= maxLines {
			break
		}
		if usedTokens+it.tokens > maxTokens {
			continue
		}
		selected = append(selected, it.e)
		usedTokens += it.tokens
	}

	if len(selected) == 0 {
		return selected
	}

	sort.Slice(selected, func(i, j int) bool {
		return selected[i].Timestamp.Before(selected[j].Timestamp)
	})
	return selected
}

func scoreEvent(e ingest.Event, rules config.RulesConfig, now time.Time) float64 {
	msg := strings.ToLower(e.Message)
	score := 0.0
	switch inferLevel(msg) {
	case "fatal", "panic":
		score += 5
	case "error":
		score += 4
	case "warn":
		score += 2
	}
	if hasKeywords(msg, rules.Keywords) {
		score += 3
	}
	age := now.Sub(e.Timestamp)
	if age < 0 {
		age = 0
	}
	if age < 10*time.Minute {
		score += 1
	} else if age < time.Hour {
		score += 0.5
	}
	return score
}

func hasKeywords(msg string, keywords []string) bool {
	msg = strings.ToLower(msg)
	for _, kw := range keywords {
		if kw == "" {
			continue
		}
		if strings.Contains(msg, strings.ToLower(kw)) {
			return true
		}
	}
	return false
}

func inferLevel(msg string) string {
	m := strings.ToLower(msg)
	switch {
	case strings.Contains(m, "panic"):
		return "panic"
	case strings.Contains(m, "fatal"):
		return "fatal"
	case strings.Contains(m, "error"), strings.Contains(m, "err "):
		return "error"
	case strings.Contains(m, "warn"):
		return "warn"
	default:
		return "info"
	}
}

func estimateTokens(s string) int {
	if s == "" {
		return 0
	}
	return (len(s) + 3) / 4
}

func formatLine(e ingest.Event) string {
	if e.Source != "" {
		return fmt.Sprintf("%s [%s] %s", e.Timestamp.Format(time.RFC3339), e.Source, e.Message)
	}
	return fmt.Sprintf("%s %s", e.Timestamp.Format(time.RFC3339), e.Message)
}

func localSummary(events []ingest.Event, rules config.RulesConfig) string {
	if len(events) == 0 {
		return "No events."
	}
	var minT, maxT time.Time
	var errCount, warnCount, infoCount int
	keywordCounts := map[string]int{}
	sourceCounts := map[string]int{}
	for i, e := range events {
		if i == 0 || e.Timestamp.Before(minT) {
			minT = e.Timestamp
		}
		if i == 0 || e.Timestamp.After(maxT) {
			maxT = e.Timestamp
		}
		lvl := inferLevel(e.Message)
		switch lvl {
		case "error", "fatal", "panic":
			errCount++
		case "warn":
			warnCount++
		default:
			infoCount++
		}
		if e.Source != "" {
			sourceCounts[e.Source]++
		}
		for _, kw := range rules.Keywords {
			if kw == "" {
				continue
			}
			if strings.Contains(strings.ToLower(e.Message), strings.ToLower(kw)) {
				keywordCounts[kw]++
			}
		}
	}
	total := len(events)
	errorRate := 0.0
	if total > 0 {
		errorRate = float64(errCount) / float64(total)
	}
	return buildLocalSummaryText(minT, maxT, total, errCount, warnCount, infoCount, errorRate, keywordCounts, sourceCounts)
}

func buildLocalSummaryText(minT, maxT time.Time, total, errCount, warnCount, infoCount int, errorRate float64, keywordCounts, sourceCounts map[string]int) string {
	lines := []string{
		fmt.Sprintf("Window: %s -> %s", minT.Format(time.RFC3339), maxT.Format(time.RFC3339)),
		fmt.Sprintf("Total events: %d", total),
		fmt.Sprintf("Error rate: %.4f", errorRate),
		fmt.Sprintf("Levels: error=%d warn=%d info=%d", errCount, warnCount, infoCount),
	}
	if len(keywordCounts) > 0 {
		lines = append(lines, "Keyword hits:")
		for _, kv := range topCounts(keywordCounts, 5) {
			lines = append(lines, fmt.Sprintf("- %s: %d", kv.key, kv.val))
		}
	}
	if len(sourceCounts) > 0 {
		lines = append(lines, "Top sources:")
		for _, kv := range topCounts(sourceCounts, 5) {
			lines = append(lines, fmt.Sprintf("- %s: %d", kv.key, kv.val))
		}
	}
	return strings.Join(lines, "\n")
}

type kv struct {
	key string
	val int
}

func topCounts(m map[string]int, n int) []kv {
	items := make([]kv, 0, len(m))
	for k, v := range m {
		items = append(items, kv{key: k, val: v})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].val == items[j].val {
			return items[i].key < items[j].key
		}
		return items[i].val > items[j].val
	})
	if n > 0 && len(items) > n {
		items = items[:n]
	}
	return items
}
