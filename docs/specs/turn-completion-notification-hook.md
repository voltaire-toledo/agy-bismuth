# SPEC: Turn Completion Notification Hook (`turn-completion-notifier`)

| Status | Ready for Implementation |
| :--- | :--- |
| **Author** | Voltaire Toledo |
| **Target Harness** | Google Antigravity CLI (`agy`) / Antigravity Desktop App |
| **Subsystem** | Lifecycle Hooks (`hooks.json`) & Installers |
| **Created** | 2026-10-08 |
| **Updated** | 2026-11-23 |

---

## 1. Executive Summary

When developers run complex or long-running tasks in Google Antigravity CLI, they frequently context-switch to other windows (browser, IDE, documentation). Currently, there is no automatic audio or desktop cue when Antigravity finishes generating a response and returns control to the terminal.

This specification defines the architecture, payload contracts, and cross-platform implementation for an audible and visual notification hook that triggers upon turn completion using Antigravity's native `Stop` lifecycle event.

---

## 2. Requirements & Constraints

### 2.1 Functional Requirements
- **FR-1**: Emit a configurable notification (audio chime, terminal bell `\a`, or desktop toast) when Antigravity finishes a turn.
- **FR-2**: Only notify when the turn stops cleanly (`terminationReason: "model_stop"` and `fullyIdle: true`). Avoid false alarms during intermediate tool executions or user cancellations.
- **FR-3**: Support cross-platform execution (Windows, macOS, Linux) without third-party package dependencies (`pip` / `npm`).

### 2.2 Non-Functional & Performance Constraints
- **NFR-1 (Latency)**: Execution must finish in `< 50ms` to adhere to plugin performance standards.
- **NFR-2 (Non-blocking Audio)**: Audio playback must be asynchronous / non-blocking so it never delays terminal readiness.
- **NFR-3 (Strict Contract Compliance)**: Must consume `stdin` completely and emit valid JSON (`{"decision": ""}`) on `stdout` without polluting the terminal stream.
- **NFR-4 (Graceful Degradation)**: If audio hardware, notification daemons, or sound files are missing, fail silently with exit code `0`.

---

## 3. Architecture & Antigravity Hook Contract

### 3.1 Lifecycle Hook Placement
Antigravity supports lifecycle hooks declared in `hooks.json` at:
- **Workspace/Plugin Root**: `.agents/hooks.json` or `<plugin_root>/hooks.json`
- **Global Config**: `~/.gemini/config/hooks.json`

```mermaid
sequenceDiagram
    autonumber
    actor User as Human Developer
    participant Ag as Antigravity CLI
    participant Hook as notify_done.py (Stop Hook)
    participant Audio as OS Audio / Notifier

    User->>Ag: Prompt / Request
    Ag->>Ag: Reasoning & Tool Calls
    Ag->>Ag: Final Turn Response Generated
    Note over Ag: Loop terminates (terminationReason: model_stop)
    Ag->>Hook: JSON metadata via stdin
    Hook->>Audio: Async chime / toast
    Hook-->>Ag: '{"decision":""}' via stdout (exit 0)
    Ag-->>User: Terminal prompt ready for input
```

### 3.2 Input Contract (`stdin`)
When the execution loop terminates, Antigravity sends JSON metadata via `stdin`:

```json
{
  "conversationId": "46b0e117-421e-4536-9d3b-928e33d42f57",
  "workspacePaths": ["/path/to/workspace"],
  "transcriptPath": "/home/user/.gemini/antigravity-cli/brain/46b0e117.../logs/transcript.jsonl",
  "artifactDirectoryPath": "/home/user/.gemini/antigravity-cli/brain/46b0e117...",
  "modelName": "Gemini 3.8 Flash",
  "executionNum": 1,
  "terminationReason": "model_stop",
  "error": "",
  "fullyIdle": true
}
```

### 3.3 Output Contract (`stdout`)
Antigravity expects a JSON response on `stdout`. Any non-`"continue"` decision allows the agent to stop cleanly:

```json
{
  "decision": ""
}
```

---

## 4. Proposed Implementation

### 4.1 Script: `scripts/notify_done.py`
Consistent with the plugin's standard library Python architecture (`statusline.py`), a unified script handles all platforms without external dependencies:

```python
#!/usr/bin/env python3
"""
scripts/notify_done.py
Ultra-fast (<20ms) cross-platform turn completion notifier for Google Antigravity.
"""

import sys
import json
import os
import platform

def play_chime():
    system = platform.system()
    script_dir = os.path.dirname(os.path.abspath(__file__))
    sound_path = os.path.normpath(os.path.join(script_dir, "..", "assets", "sounds", "chime.wav"))

    try:
        if system == "Windows":
            import winsound
            if os.path.exists(sound_path):
                winsound.PlaySound(sound_path, winsound.SND_FILENAME | winsound.SND_ASYNC)
            else:
                winsound.MessageBeep(winsound.MB_OK)
        elif system == "Darwin":
            cmd = f'afplay "{sound_path}" &' if os.path.exists(sound_path) else "afplay /System/Library/Sounds/Tink.aiff &"
            os.system(f"{cmd} >/dev/null 2>&1")
        else:
            if os.path.exists(sound_path):
                os.system(f'paplay "{sound_path}" & >/dev/null 2>&1')
            else:
                sys.stderr.write("\\a")
                sys.stderr.flush()
    except Exception:
        pass

def main():
    # 1. Read input payload from stdin
    try:
        raw_input = sys.stdin.read()
        payload = json.loads(raw_input) if raw_input.strip() else {}
    except Exception:
        payload = {}

    termination_reason = payload.get("terminationReason", "model_stop")
    fully_idle = payload.get("fullyIdle", True)

    # 2. Trigger notification only on clean model completion
    if termination_reason == "model_stop" and fully_idle:
        play_chime()

    # 3. Always respond with valid JSON to satisfy the hook contract
    sys.stdout.write(json.dumps({"decision": ""}))
    sys.stdout.flush()

if __name__ == "__main__":
    main()
```

### 4.2 Hook Declaration (`hooks.json`)
Registered within `VT-Antigravity-Plugin/hooks.json`:

```json
{
  "turn-notifier": {
    "enabled": true,
    "Stop": [
      {
        "type": "command",
        "command": "python scripts/notify_done.py",
        "timeout": 5
      }
    ]
  }
}
```

### 4.3 Per-Persona & Per-Project Chime Routing (`chime-map.json`)

Because Antigravity merges global and workspace `hooks.json` files sequentially (which would cause double-chiming if individual repos declared their own `Stop` hooks), **a single plugin-level `Stop` hook** handles all routing deterministically with **zero inference tokens**.

`scripts/notify_done.py` reads `workspacePaths[0]` from the `stdin` JSON payload and resolves the target `.wav` file in strict priority order:

1. **Workspace-local override:** `<workspace>/.agents/chime.wav` (if present).
2. **Explicit project path match:** `projects[<workspace>]` in `chime-map.json`.
3. **Per-persona match (zero-token regex):** Scans `<workspace>/AGENTS.md` for a bound persona reference (e.g., `.agents/roles/<Persona>/`) and looks up `personas[<Persona>]` in `chime-map.json`.
4. **Default fallback:** `default` in `chime-map.json`, falling back to `<plugin_root>/assets/sounds/chime.wav`.

#### `chime-map.json` Schema & Location (Cross-Platform)
- **Default location:** `~/.gemini/config/chime-map.json` (or `<shared_audio_dir>/chime-map.json`), overridable via the `AGY_CHIME_MAP` environment variable.
- **Path handling:** Relative filenames resolve against the directory containing `chime-map.json`; `~` and forward/backslashes are normalized across Windows, macOS, and Linux (`os.path.expanduser` + `os.path.normpath`).
- **Audio playback:** Handled cross-platform by `scripts/notify_done.py` (`winsound` on Windows, `afplay` on macOS, `paplay`/`aplay` with `\a` fallback on Linux).

```json
{
  "default": "tunetank.com_data-select-safely.wav",
  "personas": {
    "Kipp": "tunetank.com_data-select-safely.wav",
    "Homer": "mixkit-confirmation-tone-2867.wav",
    "Rita": "orchestral-alert.wav",
    "Casper": "mixkit-elevator-tone-2863.wav",
    "Hunter": "UI-Alert-02.wav",
    "MattFinish": "chime-2-sparkle.wav",
    "Paige": "tunetank.com_alert-positive-chimes.wav",
    "Sandy": "chime-1-levelup.wav"
  },
  "projects": {
    "~/QODE/01-infrastructure": "UI-Alert-03.wav"
  }
}
```

---

## 5. Installation & Target System Integration

When `installers/install.ps1` (Windows) or `installers/install.sh` (macOS/Linux) installs `vt-antigravity-plugin` on a target system, it must include the turn-completion notifier as part of the standard install:

1. **Plugin Hook Registration:** Ensure `hooks.json` in the installed plugin enables `turn-notifier` pointing to `python scripts/notify_done.py` (using `PLUGIN_ROOT` / relative path).
2. **Default Sound & Map Seeding:**
   - Bundle `assets/sounds/chime.wav` inside the plugin.
   - If no `chime-map.json` exists at the target config path, seed a starter `chime-map.json` pointing `"default"` to the bundled chime (never overwrite an existing user `chime-map.json`).
3. **Prevent Double-Chiming:**
   - In `~/.gemini/antigravity-cli/settings.json`, set `"notifications": false` (or prompt/flag during install) so the built-in CLI terminal bell does not fire alongside the `Stop` hook.
   - **Desktop App Note:** Because `~/.gemini/config/` plugins/hooks are shared by both `agy` CLI and the Antigravity Desktop App, the `Stop` hook fires in both. If the Desktop App's own built-in sound is enabled in UI settings, disable it there to avoid double-chiming.
   - **Legacy Hooks:** Warn if conflicting `Stop` audio hooks (e.g., `moshi-hook`) are detected in `~/.gemini/config/hooks.json`.
4. **Interactive Persona Onboarding (Hermes Starter Pack):**
   - At install time, prompt the user to select which starter agent personas they want to establish on the target system.
   - Bundle a curated starter set of agent personas ported from **Hermes** and optimized for Antigravity (Tier 1 `AGENTS.md` / `.agents/roles/<Persona>/` format).
   - For each selected persona, scaffold the role package into the target workspace/config and pre-populate its matching sound entry in `chime-map.json` (skipping or allowing custom selection in non-interactive/CI mode).

---

## 6. Verification & Testing Plan

1. **CLI Simulation**:
   ```bash
   echo '{"terminationReason":"model_stop","fullyIdle":true}' | python scripts/notify_done.py
   ```
   - **Verification**: Output is exactly `{"decision": ""}` and audio chime plays cleanly without error.

2. **Negative Test (Error / Abort)**:
   ```bash
   echo '{"terminationReason":"error","error":"timeout"}' | python scripts/notify_done.py
   ```
   - **Verification**: Output is `{"decision": ""}`; no chime plays.

3. **Benchmarking**:
   - Verify execution time is `< 30ms` using `Measure-Command` (PowerShell) or `hyperfine`.
