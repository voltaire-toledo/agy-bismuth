package main

import (
	"fmt"
	"os"
)

const boilerplateConfigJSON = `{
  "cache": {
    "dial_100": "\u25cf",
    "dial_75": "\u25d5",
    "dial_50": "\u25d1",
    "dial_25": "\u25d4",
    "dial_0": "\u25cb",
    "icon_fire": "\uf06d",
    "icon_sun": "\uf185",
    "icon_half": "\uf2c9",
    "icon_low": "\uf2cb",
    "icon_snow": "\uf2dc",
    "color_cold": [[148, 163, 184], [96, 165, 250]],
    "color_high": [[16, 185, 129], [52, 211, 153]],
    "color_med": [[132, 204, 22], [163, 230, 53]],
    "color_low": [[245, 158, 11], [251, 191, 36]]
  },
  "context": {
    "pill_cap_left": "\ue0b6",
    "pill_cap_right": "\ue0b4",
    "color_unfilled_bg": [55, 65, 81],
    "color_unfilled_fg": [241, 245, 249],
    "icon_100": "\uf240",
    "icon_75": "\uf241",
    "icon_50": "\uf242",
    "icon_25": "\uf243",
    "icon_0": "\uf244",
    "color_high": [[251, 113, 133], [225, 29, 72]],
    "color_med": [[251, 146, 60], [234, 88, 12]],
    "color_low": [[250, 204, 21], [217, 119, 6]],
    "color_safe": [[52, 211, 153], [110, 231, 183]]
  },
  "model": {
    "icon": "\uf51b",
    "claude_icon": "\uec82",
    "effort_low_icon": "\udb82\udd1f",
    "effort_med_icon": "\udb82\udd22",
    "effort_high_icon": "\udb82\udd25",
    "effort_xhigh_icon": "\udb82\udd28",
    "color_start": [0, 210, 255],
    "color_end": [168, 85, 247],
    "claude_color_start": [217, 119, 6],
    "claude_color_end": [249, 115, 22]
  },
  "separator": {
    "icon": "\ue0b1",
    "color": [100, 116, 139]
  },
  "quota_5h": {
    "icon": "\uf017",
    "color_start": [253, 186, 116],
    "color_end": [249, 115, 22]
  },
  "quota_weekly": {
    "icon": "\uf073",
    "color_start": [147, 197, 253],
    "color_end": [96, 165, 250]
  },
  "cost": {
    "icon": "\udb82\udc20",
    "color_start": [192, 132, 252],
    "color_end": [244, 114, 182]
  },
  "workspace": {
    "folder_icon": "\uf07c",
    "branch_icon": "\uf418",
    "color_start": [147, 197, 253],
    "color_end": [96, 165, 250]
  },
  "permissions": {
    "sandbox": {
      "icon": "\udb81\udffe",
      "label": "Sandbox",
      "label_narrow": "SBX",
      "color_start": [52, 211, 153],
      "color_end": [110, 231, 183]
    },
    "auto": {
      "icon": "\udb85\udc0b",
      "label": "Auto",
      "label_narrow": "Auto",
      "color_start": [245, 158, 11],
      "color_end": [251, 191, 36]
    },
    "review": {
      "icon": "\ueb33",
      "label": "Review",
      "label_narrow": "Ask",
      "color_start": [96, 165, 250],
      "color_end": [147, 197, 253]
    },
    "strict": {
      "icon": "\uf023",
      "label": "Strict",
      "label_narrow": "Strict",
      "color_start": [244, 63, 94],
      "color_end": [225, 29, 72]
    }
  },
  "chime": {
    "enabled": true,
    "done_sound": "assets/sounds/chime.wav",
    "question_sound": "assets/sounds/quick-ping.wav",
    "sound": "assets/sounds/chime.wav",
    "show_in_statusline": true,
    "position": "first",
    "icon_enabled": "\uf0f3",
    "icon_disabled": "\uf1f6",
    "icon_waiting": "\udb84\udd6b",
    "color_enabled": [52, 211, 153],
    "color_disabled": [100, 116, 139],
    "color_waiting": [250, 204, 21]
  },
  "notifications": {
    "desktop_enabled": true,
    "webhook_url": "",
    "webhook_format": "auto",
    "webhook_events": ["done", "question"]
  },
  "rtk": {
    "enabled": true,
    "skip_patterns": []
  },
  "post_edit": {
    "enabled": true,
    "auto_format": true,
    "terraform_validate": true,
    "disabled_extensions": []
  },
  "guardrails": {
    "enabled": true,
    "context_warn_pcts": [75, 90],
    "kv_cache_ttl_seconds": {
      "gemini-4": 3600,
      "gemini-3": 3600,
      "gemini-2.5": 300,
      "claude-1h": 3600,
      "claude": 300,
      "gpt": 300,
      "default": 300
    },
    "max_session_usd": 0.0,
    "warn_session_usd": 2.0,
    "max_identical_cmd_failures": 5
  }
}
`

func generateBoilerplateConfig(outPath string, force bool) error {
	if outPath == "" {
		outPath = "configuration.json"
	}
	if !force {
		if _, err := os.Stat(outPath); err == nil {
			return fmt.Errorf("%s already exists (use --force to overwrite)", outPath)
		}
	}
	if err := os.WriteFile(outPath, []byte(boilerplateConfigJSON), 0o644); err != nil {
		return fmt.Errorf("failed to write %s: %w", outPath, err)
	}
	fmt.Printf("Created boilerplate configuration at %s\n", outPath)
	return nil
}
