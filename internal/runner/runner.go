package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"logs-watcher/internal/actions/email"
	"logs-watcher/internal/actions/github"
	"logs-watcher/internal/analyze"
	"logs-watcher/internal/config"
	"logs-watcher/internal/ingest"
	"logs-watcher/internal/state"
)

type Runner struct {
	Cfg      config.Config
	Source   ingest.Source
	Analyzer analyze.Analyzer
	Store    *state.Store
	Email    email.Sender
	GitHub   github.Client
	DryRun   bool
	Logf     func(format string, args ...any)
}

func (r Runner) Run(ctx context.Context) error {
	startRun := time.Now()
	window := time.Duration(r.Cfg.Ingest.WindowMinutes) * time.Minute
	events, err := r.Source.Fetch(window, r.Cfg.Ingest.MaxEvents)
	if err != nil {
		r.updateStatus(err, 0, false)
		return err
	}
	if len(events) == 0 {
		r.updateStatus(nil, 0, false)
		return nil
	}
	summary, err := r.Analyzer.Summarize(ctx, events, r.Cfg.Rules)
	if err != nil {
		if analyze.IsSkip(err) {
			r.updateStatus(nil, len(events), false)
			r.logStats(len(events), 0, false, true, time.Since(startRun))
			return nil
		}
		r.updateStatus(err, len(events), false)
		r.logStats(len(events), 0, false, false, time.Since(startRun))
		return err
	}
	if !shouldAlert(summary, r.Cfg.Rules) {
		r.updateStatus(nil, len(events), false)
		r.logStats(len(events), 0, true, true, time.Since(startRun))
		return nil
	}
	if r.Cfg.Dedupe.Enabled {
		if fp := analyze.FingerprintEvents(events, r.Cfg.Ingest.WindowMinutes); fp != "" {
			summary.Fingerprint = fp
		} else if summary.Fingerprint == "" {
			summary.Fingerprint = "unknown"
		}
	}

	now := time.Now()
	if r.Cfg.Dedupe.Enabled && r.Store != nil {
		ttl := time.Duration(r.Cfg.Dedupe.TTLMinutes) * time.Minute
		r.Store.Prune(now, ttl)
		if r.Store.Seen(summary.Fingerprint, now, ttl) {
			return nil
		}
		_ = r.Store.Save()
	}

	start := now.Add(-window)
	title := fmt.Sprintf("[%s] Log alert %s", r.Cfg.App.Name, summary.Severity)
	body := buildBody(summary, start, now)

	if r.DryRun {
		r.updateStatus(nil, len(events), true)
		r.logStats(len(events), 1, true, true, time.Since(startRun))
		return nil
	}

	var errs []string
	if r.Cfg.Actions.GitHub.Enabled {
		exists, err := r.GitHub.IssueExists(ctx, summary.Fingerprint)
		if err == nil && exists {
			r.updateStatus(nil, len(events), true)
			return nil
		}
		if err := r.GitHub.CreateIssue(ctx, title, body, r.Cfg.Actions.GitHub.Labels); err != nil {
			errs = append(errs, "github: "+err.Error())
		}
	}
	if r.Cfg.Actions.Email.Enabled {
		if err := r.Email.Send(ctx, title, body); err != nil {
			errs = append(errs, "email: "+err.Error())
		}
	}
	if len(errs) > 0 {
		r.updateStatus(errors.New(strings.Join(errs, "; ")), len(events), true)
		r.logStats(len(events), 1, true, false, time.Since(startRun))
		return errors.New(strings.Join(errs, "; "))
	}
	r.updateStatus(nil, len(events), true)
	r.logStats(len(events), 1, true, true, time.Since(startRun))
	return nil
}

func (r Runner) logStats(events int, alerts int, usedLLM bool, success bool, dur time.Duration) {
	if r.Store == nil {
		return
	}
	r.Store.SetMeta("metrics:last_run_events", fmt.Sprintf("%d", events))
	r.Store.SetMeta("metrics:last_run_alerts", fmt.Sprintf("%d", alerts))
	r.Store.SetMeta("metrics:last_run_used_llm", fmt.Sprintf("%t", usedLLM))
	r.Store.SetMeta("metrics:last_run_success", fmt.Sprintf("%t", success))
	r.Store.SetMeta("metrics:last_run_ms", fmt.Sprintf("%d", dur.Milliseconds()))
	_ = r.Store.Save()

	if r.Logf != nil {
		payload := map[string]any{
			"event":       "run_metrics",
			"events":      events,
			"alerts":      alerts,
			"used_llm":    usedLLM,
			"success":     success,
			"duration_ms": dur.Milliseconds(),
			"timestamp":   time.Now().Format(time.RFC3339),
		}
		if b, err := json.Marshal(payload); err == nil {
			r.Logf("%s", string(b))
		}
	}
}

func (r Runner) updateStatus(err error, events int, alerted bool) {
	if r.Store == nil {
		return
	}
	now := time.Now().Format(time.RFC3339)
	r.Store.SetMeta("status:last_run", now)
	r.Store.SetMeta("status:last_events", fmt.Sprintf("%d", events))
	if err != nil {
		r.Store.SetMeta("status:last_error", err.Error())
	} else {
		r.Store.SetMeta("status:last_error", "")
	}
	if alerted {
		r.Store.SetMeta("status:last_alert", now)
	}
	_ = r.Store.Save()
}

func shouldAlert(s analyze.Summary, rules config.RulesConfig) bool {
	if severityRank(s.Severity) >= severityRank(rules.SeverityThreshold) {
		return true
	}
	if s.ErrorRate >= rules.MinErrorRate && rules.MinErrorRate > 0 {
		return true
	}
	for _, kw := range rules.Keywords {
		if containsKeyword(s, kw) {
			return true
		}
	}
	return false
}

func containsKeyword(s analyze.Summary, kw string) bool {
	kw = strings.ToLower(kw)
	if strings.Contains(strings.ToLower(s.Summary), kw) {
		return true
	}
	for _, signal := range s.Signals {
		if strings.Contains(strings.ToLower(signal), kw) {
			return true
		}
	}
	return false
}

func severityRank(s string) int {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "critical":
		return 4
	case "high":
		return 3
	case "medium":
		return 2
	case "low":
		return 1
	default:
		return 0
	}
}

func buildBody(s analyze.Summary, start, end time.Time) string {
	lines := []string{
		fmt.Sprintf("Window: %s -> %s", start.Format(time.RFC3339), end.Format(time.RFC3339)),
		fmt.Sprintf("Severity: %s", s.Severity),
		fmt.Sprintf("Error rate: %.4f", s.ErrorRate),
		"",
		"Summary:",
		s.Summary,
		"",
		"Signals:",
		strings.Join(s.Signals, "\n"),
		"",
		"Recommended actions:",
		strings.Join(s.RecommendedActions, "\n"),
		"",
		fmt.Sprintf("Fingerprint: %s", s.Fingerprint),
	}
	return strings.Join(lines, "\n")
}
