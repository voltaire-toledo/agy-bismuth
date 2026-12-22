---
name: insights-reporter
description: Generate zero-token local Antigravity CLI analytics, Lean 3 M's waste diagnostics, and empirical per-model KV cache TTL reports from local session transcripts.
---

# Antigravity Insights Reporter Skill

Use this skill when the user asks for session telemetry, token/cost insights, KV cache hit-rate diagnostics, Lean 3 M's (Muda/Mura/Muri) reports, or empirical per-model KV cache timeout analysis.

## Running Local Insights (Zero-Token)

All analytics run locally against `~/.gemini/antigravity-cli/brain/*/.system_generated/logs/transcript.jsonl` using the compiled Go binary (`scripts/statusline`).

### Markdown Summary (Terminal / Chat)
```bash
~/.gemini/config/plugins/agy-bismuth/scripts/statusline insights --days 30
```

### Interactive HTML Dashboard
```bash
~/.gemini/config/plugins/agy-bismuth/scripts/statusline insights --days 30 --format html --out /tmp/antigravity-insights.html
```

### JSON Export
```bash
~/.gemini/config/plugins/agy-bismuth/scripts/statusline insights --days 7 --format json
```

## Empirical KV Cache TTL Calibration

To measure the actual observed KV cache expiration timeout per model on this machine (e.g., 60m on Gemini 4 vs. 5m on Claude ephemeral) and optionally persist discovered TTLs into `scripts/config.json`:

```bash
~/.gemini/config/plugins/agy-bismuth/scripts/statusline context-guard --detect-ttl
~/.gemini/config/plugins/agy-bismuth/scripts/statusline context-guard --detect-ttl --save
```

## Repo Taskfile Shortcuts
- `task insights` (supports `DAYS=7 FORMAT=html OUT=insights.html`)
- `task ttl:detect`
