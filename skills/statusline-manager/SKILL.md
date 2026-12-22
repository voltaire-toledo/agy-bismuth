---
name: statusline-manager
description: Manage, test, customize, and diagnostic the Antigravity high-speed statusline renderer.
---

# Statusline Manager Skill

Use this skill when diagnosing, customizing, or testing the Antigravity CLI statusline.

## Overview
The statusline displays real-time telemetry at the bottom of the Antigravity TUI terminal:
- **Model**: Active model and reasoning effort.
- **Context Window**: Total input tokens vs. model context limit (e.g. 1M) with visual battery gauge.
- **KV Cache**: Cached input tokens, hit rate percentage, and temperature gauge (Cold ○ / Warm / Hot 󰈸).
- **Cost & Turn Footprint**: Non-cached tokens spent and estimated turn cost.

## Testing the Statusline
Pass synthetic JSON through STDIN to the compiled Go binary:

```bash
echo '{"model":{"display_name":"Gemini 2.5 Pro","effort":"high"},"input_tokens":1200,"cache_read_tokens":4000,"output_tokens":300}' | ~/.gemini/config/plugins/agy-bismuth/scripts/statusline
```

Or run the built-in health check:
```bash
~/.gemini/config/plugins/agy-bismuth/scripts/statusline health
```

## Troubleshooting
1. **Garbled or Missing Characters**:
   - Verify that your terminal emulator (e.g., Windows Terminal, iTerm2, WezTerm) is configured with a **Nerd Font** (JetBrains Mono NF, MesloLGS NF, FiraCode NF).
2. **UTF-8 Warnings on Windows**:
   - If calling via PowerShell, ensure `$OutputEncoding = [System.Text.Encoding]::UTF8`.
3. **Execution Latency**:
   - The compiled Go binary runs in `<15ms` with zero runtime dependencies.
