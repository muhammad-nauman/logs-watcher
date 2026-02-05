package config

import (
	"errors"
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

func Load(path string) (Config, error) {
	var cfg Config
	b, err := os.ReadFile(path)
	if err != nil {
		return cfg, err
	}
	expanded := os.ExpandEnv(string(b))
	if err := yaml.Unmarshal([]byte(expanded), &cfg); err != nil {
		return cfg, err
	}
	if err := cfg.Validate(); err != nil {
		return cfg, err
	}
	return cfg, nil
}

func (c Config) Validate() error {
	if c.App.IntervalMinutes <= 0 {
		return errors.New("app.interval_minutes must be > 0")
	}
	if c.Ingest.WindowMinutes <= 0 {
		return errors.New("ingest.window_minutes must be > 0")
	}
	if c.Ingest.Mode != "local" && c.Ingest.Mode != "cloudwatch" {
		return fmt.Errorf("ingest.mode must be local or cloudwatch")
	}
	if c.Ingest.MaxEvents <= 0 {
		return errors.New("ingest.max_events must be > 0")
	}
	if c.Analyze.MaxInputTokens < 0 {
		return errors.New("analyze.max_input_tokens must be >= 0")
	}
	if c.Analyze.MaxLines < 0 {
		return errors.New("analyze.max_lines must be >= 0")
	}
	switch c.Analyze.Provider {
	case "openai", "anthropic", "gemini", "custom":
	default:
		return errors.New("analyze.provider must be openai, anthropic, gemini, or custom")
	}
	if c.Analyze.Provider != "custom" {
		if c.Analyze.APIKey == "" {
			return errors.New("analyze.api_key required for provider")
		}
		if c.Analyze.Model == "" {
			return errors.New("analyze.model required for provider")
		}
	}
	if c.Analyze.DailyBudgetUSD < 0 {
		return errors.New("analyze.daily_budget_usd must be >= 0")
	}
	if c.Analyze.DailyBudgetUSD > 0 {
		if c.Analyze.Pricing.InputPer1KUSD <= 0 || c.Analyze.Pricing.OutputPer1KUSD <= 0 {
			if _, ok := PricingForModel(c.Analyze.Model); !ok {
				return errors.New("analyze.pricing.input_per_1k_usd and output_per_1k_usd must be > 0 when daily budget is set and model has no default pricing")
			}
		}
	}
	if c.Analyze.Provider == "openai" && c.Analyze.OpenAIAPI != "" {
		if c.Analyze.OpenAIAPI != "responses" && c.Analyze.OpenAIAPI != "chat" {
			return errors.New("analyze.openai_api must be responses or chat")
		}
	}
	if c.Ingest.Mode == "local" && len(c.Ingest.Local.Paths) == 0 {
		return errors.New("ingest.local.paths required when mode=local")
	}
	if c.Ingest.Mode == "cloudwatch" && len(c.Ingest.CloudWatch.LogGroups) == 0 {
		return errors.New("ingest.cloudwatch.log_groups required when mode=cloudwatch")
	}
	if c.Actions.Email.Enabled {
		if c.Actions.Email.Provider != "smtp" && c.Actions.Email.Provider != "ses" {
			return errors.New("actions.email.provider must be smtp or ses")
		}
		if c.Actions.Email.Provider == "smtp" && c.Actions.Email.SMTP.Host == "" {
			return errors.New("actions.email.smtp.host required")
		}
		if c.Actions.Email.Provider == "ses" && c.Actions.Email.SES.Region == "" {
			return errors.New("actions.email.ses.region required")
		}
	}
	if c.Actions.GitHub.Enabled {
		if c.Actions.GitHub.Repo == "" {
			return errors.New("actions.github.repo required")
		}
		if c.Actions.GitHub.Token == "" {
			return errors.New("actions.github.token required")
		}
	}
	if c.State.Path == "" {
		return errors.New("state.path required")
	}
	return nil
}
