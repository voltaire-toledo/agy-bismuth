---
name: insights
description: Run a zero-token local Antigravity CLI insights & Lean 3 M's (Muda/Mura/Muri) Markdown report from local session transcripts. Invoke with /insights (optionally specifying a day window, e.g. "/insights 7").
---

# `/insights` — Local Antigravity Insights & Lean 3 M's Report

Run the local zero-token transcript analyzer and present the Markdown report directly to the user.

## Steps

1. Determine the lookback window in days from the user's message (default: `30`; use `0` if the user asks for "all time").
2. Run:
   ```bash
   ~/.gemini/config/plugins/agy-bismuth/scripts/statusline insights --days <DAYS> --format md
   ```
   *(On Windows, use `"%USERPROFILE%\.gemini\config\plugins\agy-bismuth\scripts\statusline.exe" insights --days <DAYS> --format md`.)*
3. Present the key highlights (conversations, KV cache hit %, empirical per-model KV cache TTLs, command fail rate, and Lean 3 M's Muda/Mura/Muri findings) concisely to the user.
