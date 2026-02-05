package config

type Config struct {
	App     AppConfig     `yaml:"app"`
	Ingest  IngestConfig  `yaml:"ingest"`
	Analyze AnalyzeConfig `yaml:"analyze"`
	Rules   RulesConfig   `yaml:"rules"`
	Actions ActionsConfig `yaml:"actions"`
	State   StateConfig   `yaml:"state"`
	Dedupe  DedupeConfig  `yaml:"dedupe"`
}

type AppConfig struct {
	Name            string `yaml:"name"`
	Timezone        string `yaml:"timezone"`
	IntervalMinutes int    `yaml:"interval_minutes"`
}

type IngestConfig struct {
	Mode          string           `yaml:"mode"`
	WindowMinutes int              `yaml:"window_minutes"`
	MaxEvents     int              `yaml:"max_events"`
	Local         LocalConfig      `yaml:"local"`
	CloudWatch    CloudWatchConfig `yaml:"cloudwatch"`
}

type LocalConfig struct {
	Paths            []string `yaml:"paths"`
	Follow           bool     `yaml:"follow"`
	MaxBytes         int64    `yaml:"max_bytes"`
	TimestampFormats []string `yaml:"timestamp_formats"`
}

type CloudWatchConfig struct {
	Region        string   `yaml:"region"`
	LogGroups     []string `yaml:"log_groups"`
	FilterPattern string   `yaml:"filter_pattern"`
	AssumeRoleARN string   `yaml:"assume_role_arn"`
}

type AnalyzeConfig struct {
	Provider          string            `yaml:"provider"`
	APIKey            string            `yaml:"api_key"`
	Model             string            `yaml:"model"`
	PromptTemplate    string            `yaml:"prompt_template"`
	MaxTokens         int               `yaml:"max_tokens"`
	MaxInputTokens    int               `yaml:"max_input_tokens"`
	MaxLines          int               `yaml:"max_lines"`
	EnableGating      bool              `yaml:"enable_gating"`
	DailyBudgetUSD    float64           `yaml:"daily_budget_usd"`
	Pricing           PricingConfig     `yaml:"pricing"`
	Custom            CustomAIConfig    `yaml:"custom"`
	Headers           map[string]string `yaml:"headers"`
	OpenAIEndpoint    string            `yaml:"openai_endpoint"`
	OpenAIAPI         string            `yaml:"openai_api"` // responses|chat
	AnthropicEndpoint string            `yaml:"anthropic_endpoint"`
	AnthropicVersion  string            `yaml:"anthropic_version"`
	GeminiEndpoint    string            `yaml:"gemini_endpoint"`
}

type PricingConfig struct {
	InputPer1KUSD  float64 `yaml:"input_per_1k_usd"`
	OutputPer1KUSD float64 `yaml:"output_per_1k_usd"`
}

type CustomAIConfig struct {
	Endpoint     string `yaml:"endpoint"`
	BodyTemplate string `yaml:"body_template"`
}

type RulesConfig struct {
	SeverityThreshold string   `yaml:"severity_threshold"`
	MinErrorRate      float64  `yaml:"min_error_rate"`
	Keywords          []string `yaml:"keywords"`
}

type ActionsConfig struct {
	Email  EmailConfig  `yaml:"email"`
	GitHub GitHubConfig `yaml:"github"`
}

type EmailConfig struct {
	Enabled  bool       `yaml:"enabled"`
	SMTP     SMTPConfig `yaml:"smtp"`
	SES      SESConfig  `yaml:"ses"`
	Provider string     `yaml:"provider"` // smtp|ses
}

type SMTPConfig struct {
	Host     string   `yaml:"host"`
	Port     int      `yaml:"port"`
	Username string   `yaml:"username"`
	Password string   `yaml:"password"`
	From     string   `yaml:"from"`
	To       []string `yaml:"to"`
	UseTLS   bool     `yaml:"use_tls"`
}

type SESConfig struct {
	Region string   `yaml:"region"`
	From   string   `yaml:"from"`
	To     []string `yaml:"to"`
}

type GitHubConfig struct {
	Enabled bool     `yaml:"enabled"`
	Repo    string   `yaml:"repo"`
	Token   string   `yaml:"token"`
	Labels  []string `yaml:"labels"`
}

type StateConfig struct {
	Path string `yaml:"path"`
}

type DedupeConfig struct {
	Enabled    bool `yaml:"enabled"`
	TTLMinutes int  `yaml:"ttl_minutes"`
}
