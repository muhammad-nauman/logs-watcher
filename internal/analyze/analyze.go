package analyze

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"os"
	"strings"
	"time"

	"logs-watcher/internal/config"
	"logs-watcher/internal/ingest"
)

type Summary struct {
	Summary            string   `json:"summary"`
	Severity           string   `json:"severity"`
	ErrorRate          float64  `json:"error_rate"`
	Signals            []string `json:"signals"`
	RecommendedActions []string `json:"recommended_actions"`
	Fingerprint        string   `json:"fingerprint"`
	Raw                string   `json:"raw"`
}

type Analyzer interface {
	Summarize(ctx context.Context, events []ingest.Event, rules config.RulesConfig) (Summary, error)
}

type HTTPAnalyzer struct {
	Cfg    config.AnalyzeConfig
	Budget *BudgetManager
	Logf   Logf
}

type Logf func(format string, args ...any)

const summarySchemaName = "log_summary"
const defaultMaxInputTokens = 6000
const defaultMaxLines = 2000

func summarySchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"summary": map[string]any{
				"type": "string",
			},
			"severity": map[string]any{
				"type": "string",
				"enum": []string{"low", "medium", "high", "critical"},
			},
			"error_rate": map[string]any{
				"type":    "number",
				"minimum": 0,
				"maximum": 1,
			},
			"signals": map[string]any{
				"type":  "array",
				"items": map[string]any{"type": "string"},
			},
			"recommended_actions": map[string]any{
				"type":  "array",
				"items": map[string]any{"type": "string"},
			},
		},
		"required":             []string{"summary", "severity", "error_rate", "signals", "recommended_actions"},
		"additionalProperties": false,
	}
}

func (a HTTPAnalyzer) Summarize(ctx context.Context, events []ingest.Event, rules config.RulesConfig) (Summary, error) {
	prepared, localSummary, skip, reason := PrepareForLLM(events, rules, a.Cfg)
	if skip {
		return Summary{}, ErrSkip(reason)
	}
	prompt, err := buildPrompt(a.Cfg.PromptTemplate, prepared, rules, localSummary, a.Cfg.MaxLines)
	if err != nil {
		return Summary{}, err
	}
	inputTokens := estimateTokens(prompt)
	projectedOutputTokens := a.Cfg.MaxTokens
	if projectedOutputTokens <= 0 {
		projectedOutputTokens = 1200
	}
	if a.Budget != nil && a.Budget.Enabled() {
		projected := projectedCostUSD(a.Cfg, inputTokens, projectedOutputTokens)
		if !a.Budget.CanSpend(projected) {
			return Summary{}, ErrSkip("daily LLM budget reached")
		}
	}

	var summary Summary
	switch a.Cfg.Provider {
	case "custom":
		summary, err = a.callCustom(ctx, prompt)
	case "openai":
		summary, err = a.callOpenAI(ctx, prompt)
	case "anthropic":
		summary, err = a.callAnthropic(ctx, prompt)
	case "gemini":
		summary, err = a.callGemini(ctx, prompt)
	default:
		return Summary{}, fmt.Errorf("provider %q not implemented", a.Cfg.Provider)
	}
	if err != nil {
		return Summary{}, err
	}
	if a.Budget != nil && a.Budget.Enabled() {
		outputTokens := estimateTokens(summary.Raw)
		if outputTokens == 0 {
			outputTokens = estimateTokens(summary.Summary)
		}
		a.Budget.AddSpend(projectedCostUSD(a.Cfg, inputTokens, outputTokens))
	}
	return summary, nil
}

func (a HTTPAnalyzer) callCustom(ctx context.Context, prompt string) (Summary, error) {
	if a.Cfg.Custom.Endpoint == "" || a.Cfg.Custom.BodyTemplate == "" {
		return Summary{}, errors.New("analyze.custom.endpoint and analyze.custom.body_template required for provider=custom")
	}
	body := strings.ReplaceAll(a.Cfg.Custom.BodyTemplate, "{{PROMPT}}", escapeJSON(prompt))
	return a.postJSON(ctx, a.Cfg.Custom.Endpoint, json.RawMessage(body), func(b []byte) (string, error) {
		return string(b), nil
	}, parseSummary, true, func(req *http.Request) {
		for k, v := range a.Cfg.Headers {
			req.Header.Set(k, v)
		}
		if a.Cfg.APIKey != "" && req.Header.Get("Authorization") == "" {
			req.Header.Set("Authorization", "Bearer "+a.Cfg.APIKey)
		}
	})
}

func (a HTTPAnalyzer) callOpenAI(ctx context.Context, prompt string) (Summary, error) {
	api := a.Cfg.OpenAIAPI
	if api == "" {
		api = "responses"
	}
	endpoint := a.Cfg.OpenAIEndpoint
	if endpoint == "" {
		if api == "chat" {
			endpoint = "https://api.openai.com/v1/chat/completions"
		} else {
			endpoint = "https://api.openai.com/v1/responses"
		}
	}
	if api == "chat" {
		body := map[string]any{
			"model": a.Cfg.Model,
			"messages": []map[string]string{
				{"role": "user", "content": prompt},
			},
			"response_format": map[string]any{
				"type": "json_schema",
				"json_schema": map[string]any{
					"name":   summarySchemaName,
					"schema": summarySchema(),
					"strict": true,
				},
			},
			"temperature": 0,
		}
		if a.Cfg.MaxTokens > 0 {
			body["max_tokens"] = a.Cfg.MaxTokens
		}
		return a.postJSON(ctx, endpoint, body, func(b []byte) (string, error) {
			var resp struct {
				Choices []struct {
					Message struct {
						Content string `json:"content"`
					} `json:"message"`
				} `json:"choices"`
			}
			if err := json.Unmarshal(b, &resp); err != nil {
				return "", err
			}
			if len(resp.Choices) == 0 {
				return "", errors.New("openai response has no choices")
			}
			return resp.Choices[0].Message.Content, nil
		}, parseSummaryStrict, false)
	}

	body := map[string]any{
		"model": a.Cfg.Model,
		"input": prompt,
		"text": map[string]any{
			"format": map[string]any{
				"type":   "json_schema",
				"name":   summarySchemaName,
				"schema": summarySchema(),
				"strict": true,
			},
		},
		"temperature": 0,
	}
	if a.Cfg.MaxTokens > 0 {
		body["max_output_tokens"] = a.Cfg.MaxTokens
	}
	return a.postJSON(ctx, endpoint, body, func(b []byte) (string, error) {
		return extractOpenAIResponsesText(b)
	}, parseSummaryStrict, false)
}

func (a HTTPAnalyzer) callAnthropic(ctx context.Context, prompt string) (Summary, error) {
	endpoint := a.Cfg.AnthropicEndpoint
	if endpoint == "" {
		endpoint = "https://api.anthropic.com/v1/messages"
	}
	maxTokens := a.Cfg.MaxTokens
	if maxTokens <= 0 {
		maxTokens = 1200
	}
	version := a.Cfg.AnthropicVersion
	if version == "" {
		version = "2023-06-01"
	}
	body := map[string]any{
		"model":      a.Cfg.Model,
		"max_tokens": maxTokens,
		"system":     "You must respond using the tool return_summary.",
		"messages": []map[string]string{
			{"role": "user", "content": prompt},
		},
		"tools": []map[string]any{
			{
				"name":         "return_summary",
				"description":  "Return the structured log summary.",
				"input_schema": summarySchema(),
			},
		},
	}
	return a.postJSON(ctx, endpoint, body, func(b []byte) (string, error) {
		return extractAnthropicToolJSON(b)
	}, parseSummaryStrict, false, func(req *http.Request) {
		req.Header.Del("Authorization")
		req.Header.Set("x-api-key", a.Cfg.APIKey)
		req.Header.Set("anthropic-version", version)
	})
}

func (a HTTPAnalyzer) callGemini(ctx context.Context, prompt string) (Summary, error) {
	endpoint := a.Cfg.GeminiEndpoint
	if endpoint == "" {
		endpoint = fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent", a.Cfg.Model)
	} else if strings.Contains(endpoint, "{{MODEL}}") {
		endpoint = strings.ReplaceAll(endpoint, "{{MODEL}}", a.Cfg.Model)
	}
	body := map[string]any{
		"contents": []map[string]any{
			{"parts": []map[string]string{{"text": prompt}}},
		},
	}
	genCfg := map[string]any{
		"responseMimeType": "application/json",
		"responseSchema":   summarySchema(),
	}
	if a.Cfg.MaxTokens > 0 {
		genCfg["maxOutputTokens"] = a.Cfg.MaxTokens
	}
	body["generationConfig"] = genCfg
	return a.postJSON(ctx, endpoint, body, func(b []byte) (string, error) {
		var resp struct {
			Candidates []struct {
				Content struct {
					Parts []struct {
						Text string `json:"text"`
					} `json:"parts"`
				} `json:"content"`
			} `json:"candidates"`
		}
		if err := json.Unmarshal(b, &resp); err != nil {
			return "", err
		}
		if len(resp.Candidates) == 0 {
			return "", errors.New("gemini response has no candidates")
		}
		var sb strings.Builder
		for _, p := range resp.Candidates[0].Content.Parts {
			sb.WriteString(p.Text)
		}
		return sb.String(), nil
	}, parseSummaryStrict, false, func(req *http.Request) {
		req.Header.Del("Authorization")
		req.Header.Set("x-goog-api-key", a.Cfg.APIKey)
	})
}

func (a HTTPAnalyzer) postJSON(ctx context.Context, endpoint string, body any, extract func([]byte) (string, error), parse func([]byte) (Summary, error), allowFallback bool, extraHeaders ...func(*http.Request)) (Summary, error) {
	b, err := json.Marshal(body)
	if err != nil {
		return Summary{}, err
	}
	client := &http.Client{Timeout: 60 * time.Second}

	var lastErr error
	for attempt := 1; attempt <= 3; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(string(b)))
		if err != nil {
			return Summary{}, err
		}
		req.Header.Set("Content-Type", "application/json")
		if a.Cfg.APIKey != "" && req.Header.Get("Authorization") == "" {
			req.Header.Set("Authorization", "Bearer "+a.Cfg.APIKey)
		}
		for _, fn := range extraHeaders {
			fn(req)
		}

		resp, err := client.Do(req)
		if err != nil {
			logRetry(a.Logf, attempt, err)
			lastErr = err
			if !sleepBackoff(ctx, attempt) {
				break
			}
			continue
		}
		respBody, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			logRetry(a.Logf, attempt, err)
			lastErr = err
			if !sleepBackoff(ctx, attempt) {
				break
			}
			continue
		}
		if resp.StatusCode == 429 || resp.StatusCode >= 500 {
			logRetry(a.Logf, attempt, fmt.Errorf("status %d", resp.StatusCode))
			lastErr = fmt.Errorf("ai provider returned status %d: %s", resp.StatusCode, strings.TrimSpace(string(respBody)))
			if !sleepBackoff(ctx, attempt) {
				break
			}
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return Summary{}, fmt.Errorf("ai provider returned status %d: %s", resp.StatusCode, strings.TrimSpace(string(respBody)))
		}
		text, err := extract(respBody)
		if err != nil {
			return Summary{}, err
		}
		summary, err := parse([]byte(text))
		if err != nil {
			if allowFallback {
				summary = Summary{Raw: text}
			} else {
				return Summary{}, err
			}
		}
		if summary.Fingerprint == "" {
			summary.Fingerprint = hashString(summary.Raw + summary.Summary)
		}
		return summary, nil
	}
	if lastErr != nil {
		return Summary{}, lastErr
	}
	return Summary{}, errors.New("ai provider request failed")
}

func logRetry(log Logf, attempt int, err error) {
	if log == nil {
		return
	}
	log("llm retry attempt=%d err=%v", attempt, err)
}

func sleepBackoff(ctx context.Context, attempt int) bool {
	if attempt >= 3 {
		return false
	}
	base := time.Duration(attempt*attempt) * 200 * time.Millisecond
	jitter := time.Duration(rand.Intn(200)) * time.Millisecond
	wait := base + jitter
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func extractOpenAIResponsesText(b []byte) (string, error) {
	var resp struct {
		Output []struct {
			Type    string `json:"type"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"output"`
	}
	if err := json.Unmarshal(b, &resp); err != nil {
		return "", err
	}
	var sb strings.Builder
	for _, out := range resp.Output {
		if out.Type != "message" {
			continue
		}
		for _, c := range out.Content {
			if c.Type == "output_text" || c.Type == "text" {
				sb.WriteString(c.Text)
			}
		}
	}
	if sb.Len() == 0 {
		return "", errors.New("openai response has no output_text")
	}
	return sb.String(), nil
}

func extractAnthropicToolJSON(b []byte) (string, error) {
	var resp struct {
		Content []struct {
			Type  string          `json:"type"`
			Name  string          `json:"name"`
			Input json.RawMessage `json:"input"`
		} `json:"content"`
	}
	if err := json.Unmarshal(b, &resp); err != nil {
		return "", err
	}
	for _, c := range resp.Content {
		if c.Type == "tool_use" && c.Name == "return_summary" && len(c.Input) > 0 {
			return string(c.Input), nil
		}
	}
	return "", errors.New("anthropic response missing tool_use")
}

func parseSummary(b []byte) (Summary, error) {
	var s Summary
	if err := json.Unmarshal(b, &s); err == nil {
		if s.Summary != "" || s.Raw != "" {
			if s.Raw == "" {
				s.Raw = string(b)
			}
			return s, nil
		}
	}
	return Summary{}, errors.New("unable to parse summary JSON")
}

func parseSummaryStrict(b []byte) (Summary, error) {
	dec := json.NewDecoder(strings.NewReader(strings.TrimSpace(string(b))))
	dec.DisallowUnknownFields()
	var s Summary
	if err := dec.Decode(&s); err != nil {
		return Summary{}, err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return Summary{}, errors.New("unexpected trailing JSON content")
	}
	if err := validateSummary(s); err != nil {
		return Summary{}, err
	}
	s.Raw = string(b)
	return s, nil
}

func validateSummary(s Summary) error {
	if strings.TrimSpace(s.Summary) == "" {
		return errors.New("summary is required")
	}
	switch strings.ToLower(strings.TrimSpace(s.Severity)) {
	case "low", "medium", "high", "critical":
	default:
		return errors.New("severity must be low|medium|high|critical")
	}
	if s.ErrorRate < 0 || s.ErrorRate > 1 {
		return errors.New("error_rate must be between 0 and 1")
	}
	return nil
}

func buildPrompt(path string, events []ingest.Event, rules config.RulesConfig, localSummary string, maxLines int) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if maxLines <= 0 {
		maxLines = defaultMaxLines
	}
	logs := buildLogs(events, maxLines)
	rulesText := fmt.Sprintf("severity_threshold: %s\nmin_error_rate: %.4f\n", rules.SeverityThreshold, rules.MinErrorRate)
	keywords := strings.Join(rules.Keywords, ", ")

	prompt := string(b)
	prompt = strings.ReplaceAll(prompt, "{{LOGS}}", logs)
	prompt = strings.ReplaceAll(prompt, "{{RULES}}", rulesText)
	prompt = strings.ReplaceAll(prompt, "{{KEYWORDS}}", keywords)
	if strings.Contains(prompt, "{{LOCAL_SUMMARY}}") {
		prompt = strings.ReplaceAll(prompt, "{{LOCAL_SUMMARY}}", localSummary)
	} else if strings.TrimSpace(localSummary) != "" {
		prompt = "Local summary:\n" + localSummary + "\n\n" + prompt
	}
	return prompt, nil
}

func buildLogs(events []ingest.Event, maxLines int) string {
	var sb strings.Builder
	count := 0
	for _, e := range events {
		sb.WriteString(e.Timestamp.Format(time.RFC3339))
		sb.WriteString(" ")
		if e.Source != "" {
			sb.WriteString("[")
			sb.WriteString(e.Source)
			sb.WriteString("] ")
		}
		sb.WriteString(e.Message)
		sb.WriteString("\n")
		count++
		if count >= maxLines {
			break
		}
	}
	return sb.String()
}

func escapeJSON(s string) string {
	b, _ := json.Marshal(s)
	out := string(b)
	if len(out) >= 2 {
		return out[1 : len(out)-1]
	}
	return s
}

func hashString(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}
