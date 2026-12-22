---
name: insights-html
description: Generate an interactive dark-mode HTML dashboard for local Antigravity CLI analytics, KV cache diagnostics, and Lean 3 M's waste metrics. Invoke with /insights-html (optionally specifying days, e.g. "/insights-html 7" or "/insights-html 30").
---

# `/insights-html` — Interactive HTML Insights Dashboard

Generate a standalone, zero-token HTML dashboard from local Antigravity session transcripts.

## Steps

1. Determine the lookback window in days from the user's message (default: `7`; use `0` for all time) and output path (default: `/tmp/antigravity-insights.html` on macOS/Linux, `%TEMP%\antigravity-insights.html` on Windows).
2. Run:
   ```bash
   ~/.gemini/config/plugins/agy-bismuth/scripts/statusline insights --days <DAYS> --format html --out /tmp/antigravity-insights.html
   ```
   *(On Windows, use `"%USERPROFILE%\.gemini\config\plugins\agy-bismuth\scripts\statusline.exe" insights --days <DAYS> --format html --out "%TEMP%\antigravity-insights.html"`.)*
3. Return a clickable `file://` link to the generated HTML file along with a 2–3 line summary of the top metrics.
