package analyze

import (
	"encoding/json"
	"testing"
)

func TestParseSummaryStrictValid(t *testing.T) {
	b := []byte(`{"summary":"ok","severity":"high","error_rate":0.12,"signals":["s1"],"recommended_actions":["r1"]}`)
	got, err := parseSummaryStrict(b)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if got.Summary != "ok" || got.Severity != "high" || got.ErrorRate != 0.12 {
		t.Fatalf("unexpected summary: %+v", got)
	}
}

func TestParseSummaryStrictInvalid(t *testing.T) {
	cases := []struct {
		name string
		json string
	}{
		{"missing summary", `{"severity":"low","error_rate":0.1,"signals":[],"recommended_actions":[]}`},
		{"bad severity", `{"summary":"x","severity":"urgent","error_rate":0.1,"signals":[],"recommended_actions":[]}`},
		{"bad error rate", `{"summary":"x","severity":"low","error_rate":2,"signals":[],"recommended_actions":[]}`},
		{"unknown field", `{"summary":"x","severity":"low","error_rate":0.1,"signals":[],"recommended_actions":[],"extra":true}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := parseSummaryStrict([]byte(tc.json)); err == nil {
				t.Fatalf("expected error")
			}
		})
	}
}

func TestExtractOpenAIResponsesText(t *testing.T) {
	resp := map[string]any{
		"output": []map[string]any{
			{
				"type": "message",
				"content": []map[string]any{
					{"type": "output_text", "text": `{"summary":"ok","severity":"low","error_rate":0.1,"signals":[],"recommended_actions":[]}`},
				},
			},
		},
	}
	b, _ := json.Marshal(resp)
	text, err := extractOpenAIResponsesText(b)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if _, err := parseSummaryStrict([]byte(text)); err != nil {
		t.Fatalf("expected parseable summary, got %v", err)
	}
}

func TestExtractAnthropicToolJSON(t *testing.T) {
	resp := map[string]any{
		"content": []map[string]any{
			{
				"type": "tool_use",
				"name": "return_summary",
				"input": map[string]any{
					"summary": "ok",
					"severity": "medium",
					"error_rate": 0.2,
					"signals": []string{"s"},
					"recommended_actions": []string{"r"},
				},
			},
		},
	}
	b, _ := json.Marshal(resp)
	text, err := extractAnthropicToolJSON(b)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if _, err := parseSummaryStrict([]byte(text)); err != nil {
		t.Fatalf("expected parseable summary, got %v", err)
	}
}

func TestExtractGeminiContentParts(t *testing.T) {
	resp := map[string]any{
		"candidates": []map[string]any{
			{
				"content": map[string]any{
					"parts": []map[string]any{
						{"text": `{"summary":"ok","severity":"critical","error_rate":0.9,"signals":[],"recommended_actions":[]}`},
					},
				},
			},
		},
	}
	b, _ := json.Marshal(resp)

	var out struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("unexpected unmarshal error: %v", err)
	}
	if len(out.Candidates) == 0 || len(out.Candidates[0].Content.Parts) == 0 {
		t.Fatalf("missing gemini content parts")
	}
	if _, err := parseSummaryStrict([]byte(out.Candidates[0].Content.Parts[0].Text)); err != nil {
		t.Fatalf("expected parseable summary, got %v", err)
	}
}
