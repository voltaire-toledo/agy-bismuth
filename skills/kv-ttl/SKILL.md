---
name: kv-ttl
description: Empirically measure per-model KV cache expiration timeouts from local Antigravity CLI transcripts and optionally save discovered TTLs to scripts/config.json. Invoke with /kv-ttl (or "/kv-ttl save" to persist high-confidence TTLs).
---

# `/kv-ttl` — Empirical Per-Model KV Cache Timeout Detector

Measure actual observed KV cache drop-off cliffs across every model in your local Antigravity transcripts.

## Steps

1. Check if the user asked to save/persist the discovered TTLs (e.g., `/kv-ttl save` or "save them").
2. Run:
   - Inspect only:
     ```bash
     ~/.gemini/config/plugins/agy-bismuth/scripts/statusline context-guard --detect-ttl
     ```
   - Inspect & persist high-confidence TTLs to `scripts/config.json`:
     ```bash
     ~/.gemini/config/plugins/agy-bismuth/scripts/statusline context-guard --detect-ttl --save
     ```
   *(On Windows, use `"%USERPROFILE%\.gemini\config\plugins\agy-bismuth\scripts\statusline.exe" context-guard --detect-ttl`.)*
3. Summarize each model's observed TTL, confidence level, and idle-gap hit-rate buckets for the user.
