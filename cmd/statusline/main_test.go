package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"
)

var reAnsi = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func TestRenderBasicStatusline(t *testing.T) {
	payload := map[string]any{
		"model": map[string]any{
			"display_name": "Gemini 2.5 Pro",
			"id":           "gemini-2.5-pro",
			"effort":       "high",
		},
		"input_tokens":      1540,
		"cache_read_tokens": 12500,
		"output_tokens":     420,
		"total_tokens":      14460,
		"total_usd":         0.0025,
		"subagent_usd":      0.0,
		"workspace":         "D:/CODE/VT-Antigravity-Plugin",
		"current_dir":       "D:/CODE/VT-Antigravity-Plugin",
		"vcs":               map[string]any{"branch": "main", "dirty": false},
		"artifact_count":    1,
		"terminal_width":    120,
	}

	rawBytes, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("failed to marshal payload: %v", err)
	}

	cfg := loadConfig()
	goOut, baseDir := renderStatusline(string(rawBytes), cfg)
	if baseDir != "VT-Antigravity-Plugin" {
		t.Fatalf("expected baseDir VT-Antigravity-Plugin, got %q", baseDir)
	}
	clean := reAnsi.ReplaceAllString(goOut, "")
	for _, want := range []string{"VT-Antigravity-Plugin", "main", "2.5 Pro", "14k/1M", "Cache 12k(89%)"} {
		if !strings.Contains(clean, want) {
			t.Errorf("expected %q in rendered output, got %q", want, clean)
		}
	}
}

func TestReasoningEffortAndContextPill(t *testing.T) {
	cfg := loadConfig()

	for _, tc := range []struct {
		effort string
		want   string
	}{
		{"low", "\U000f091f"},
		{"med", "\U000f0922"},
		{"high", "\U000f0925"},
		{"xhigh", "\U000f0928"},
	} {
		payload := map[string]any{
			"model": map[string]any{
				"display_name": "Gemini 2.5 Pro",
				"effort":       tc.effort,
			},
			"terminal_width": 120,
		}
		raw, _ := json.Marshal(payload)
		out, _ := renderStatusline(string(raw), cfg)
		if !strings.Contains(out, tc.want) {
			t.Errorf("effort %q: expected icon %q in output, got %q", tc.effort, tc.want, out)
		}
	}

	for _, pct := range []float64{0.0, 14.0, 42.0, 78.0, 100.0} {
		pill := renderContextPill(cfg, pct, RGB{52, 211, 153}, RGB{110, 231, 183})
		if !strings.Contains(pill, "\ue0b6") || !strings.Contains(pill, "\ue0b4") {
			t.Errorf("pct %.1f: missing pill caps in %q", pct, pill)
		}
		cleanPill := reAnsi.ReplaceAllString(pill, "")
		expectedPct := fmt.Sprintf("%d%%", int(pct))
		if !strings.Contains(cleanPill, expectedPct) {
			t.Errorf("pct %.1f: expected %q in clean pill %q", pct, expectedPct, cleanPill)
		}
	}
}

func TestNarrowAndMediumWidthsAndQuotas(t *testing.T) {
	cfg := loadConfig()

	for _, width := range []int{70, 100, 130} {
		payload := map[string]any{
			"model": map[string]any{
				"display_name": "Claude 3.7 Sonnet (High)",
				"effort":       "medium",
			},
			"tool_permission":   "sandbox",
			"input_tokens":      50000,
			"cache_read_tokens": 0,
			"output_tokens":     2000,
			"workspace":         "/Users/me/QODE/antigravity-plugin-vth.mix",
			"vcs":               map[string]any{"branch": "feat/go"},
			"terminal_width":    width,
			"quota": map[string]any{
				"3p-5h": map[string]any{
					"remaining_fraction": 0.82,
					"reset_in_seconds":   5400,
				},
				"3p-weekly": map[string]any{
					"remaining_fraction": 0.65,
					"reset_in_seconds":   172800,
				},
			},
		}
		rawBytes, _ := json.Marshal(payload)
		goOut, baseDir := renderStatusline(string(rawBytes), cfg)
		if baseDir != "antigravity-plugin-vth.mix" {
			t.Errorf("width %d: expected baseDir antigravity-plugin-vth.mix, got %q", width, baseDir)
		}
		if !strings.Contains(goOut, "S\x1b[") {
			t.Errorf("width %d: expected gradient-styled Sonnet in output", width)
		}
	}
}

func TestDynamicContextWindowLimit(t *testing.T) {
	cfg := loadConfig()

	cases := []struct {
		name      string
		size      int
		totalIn   int
		wantLimit string
	}{
		{"200k decimal", 200_000, 50_000, "50k/200k"},
		{"256k binary", 262_144, 65_536, "66k/256k"},
		{"512k binary", 524_288, 100_000, "100k/512k"},
		{"1M binary", 1_048_576, 125_000, "125k/1M"},
		{"2M decimal", 2_000_000, 250_000, "250k/2M"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			payload := map[string]any{
				"model": map[string]any{
					"display_name": "Gemini 4 Neon",
					"effort":       "low",
				},
				"context_window": map[string]any{
					"context_window_size": tc.size,
					"total_input_tokens":  tc.totalIn,
				},
				"terminal_width": 120,
			}
			rawBytes, _ := json.Marshal(payload)
			goOut, _ := renderStatusline(string(rawBytes), cfg)
			cleanGo := reAnsi.ReplaceAllString(goOut, "")
			if !strings.Contains(cleanGo, tc.wantLimit) {
				t.Errorf("expected %q in rendered output, got %q", tc.wantLimit, cleanGo)
			}
		})
	}
}
