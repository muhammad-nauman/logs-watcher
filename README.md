# logs-watcher

A minimal-dependency AI logs watcher that ingests local files or CloudWatch logs, summarizes them via a pluggable AI provider, and sends alerts via email and/or GitHub issues.

## Quick start

1. Edit `configs/sample.yaml`.
2. Set env vars for secrets: `AI_API_KEY`, `SMTP_USER`, `SMTP_PASS`, `GITHUB_TOKEN` (as needed).
3. Run:

```bash
go run ./cmd/logs-watcher -config configs/sample.yaml
```

## CLI helpers
Generate a config interactively:
```bash
go run ./cmd/logs-watcher init -config configs/local-openai-smtp.yaml
```

Check status (reads `state.json`):
```bash
go run ./cmd/logs-watcher status -config configs/local-openai-smtp.yaml
go run ./cmd/logs-watcher status -config configs/local-openai-smtp.yaml --json
```

Dry-run (no alerts sent):
```bash
go run ./cmd/logs-watcher -config configs/local-openai-smtp.yaml --dry-run
```

Health/status HTTP endpoints:
```bash
go run ./cmd/logs-watcher -config configs/local-openai-smtp.yaml --http-addr :8080
# GET /healthz -> ok
# GET /status  -> JSON
```

## Run As Systemd Service
1. Build and place binary:
```bash
sudo useradd --system --no-create-home --shell /usr/sbin/nologin logs-watcher || true
go build -o logs-watcher ./cmd/logs-watcher
sudo mkdir -p /opt/logs-watcher/configs
sudo cp logs-watcher /opt/logs-watcher/
sudo cp configs/local-openai-smtp.yaml /opt/logs-watcher/configs/
sudo chown -R logs-watcher:logs-watcher /opt/logs-watcher
```
2. Install env file and service:
```bash
sudo cp deploy/logs-watcher.env.example /etc/default/logs-watcher
sudo cp deploy/logs-watcher.service /etc/systemd/system/logs-watcher.service
```
3. Edit `/etc/default/logs-watcher` with real values, then enable:
```bash
sudo systemctl daemon-reload
sudo systemctl enable --now logs-watcher
sudo systemctl status logs-watcher
```

## Providers
- `openai` uses the Responses API (or Chat Completions if `openai_api: chat`).
- `anthropic` uses the Messages API with tool-use schema enforcement.
- `gemini` uses the generateContent API with JSON schema responses.
- `custom` posts a JSON body to your own endpoint.

## Notes
- CloudWatch and SES use the default AWS credential chain (env vars, instance role).
- Dedupe is handled via a local state file plus an optional GitHub open-issue check.
- LLM gating and sampling are controlled via `analyze.enable_gating`, `analyze.max_input_tokens`, and `analyze.max_lines`.
- Local log parsing supports `ingest.local.timestamp_formats` for extracting per-line timestamps.
- Daily LLM budget cap is supported via `analyze.daily_budget_usd` and `analyze.pricing.*` (cost is estimated from token counts).
- Run metrics are logged as JSON to stdout and stored in `state.json` under `metrics:*`.
- Dedupe uses a stable fingerprint computed from normalized log content to avoid repeated alerts when summaries vary.
