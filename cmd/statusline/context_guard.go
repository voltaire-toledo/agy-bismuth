package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func clearChimeWaitingState() {
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	statePath := filepath.Join(home, ".gemini", "antigravity-cli", ".chime_state.json")
	_ = os.Remove(statePath)
}

type transcriptGuardMetrics struct {
	TotalUSD               float64
	ConsecutiveCmdFailures int
	FailingCommand         string
}

func inspectTranscriptForGuard(transcriptPath string) transcriptGuardMetrics {
	var m transcriptGuardMetrics
	if transcriptPath == "" {
		return m
	}
	f, err := os.Open(transcriptPath)
	if err != nil {
		return m
	}
	defer f.Close()

	type cmdOutcome struct {
		cmd    string
		failed bool
	}
	var outcomes []cmdOutcome

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var entry map[string]any
		if json.Unmarshal([]byte(line), &entry) != nil {
			continue
		}
		if usd, ok := entry["total_usd"].(float64); ok && usd > m.TotalUSD {
			m.TotalUSD = usd
		}
		if cost, ok := entry["cost_usd"].(float64); ok && cost > 0 {
			m.TotalUSD += cost
		}
		if entry["type"] == "TOOL_RESULT" || entry["type"] == "COMMAND_RESULT" {
			cmdStr, _ := entry["command"].(string)
			if cmdStr != "" {
				failed := false
				if ec, ok := entry["exit_code"].(float64); ok && ec != 0 {
					failed = true
				}
				if isErr, ok := entry["is_error"].(bool); ok && isErr {
					failed = true
				}
				outcomes = append(outcomes, cmdOutcome{cmd: cmdStr, failed: failed})
			}
		}
	}

	streak := 0
	failingCmd := ""
	for i := len(outcomes) - 1; i >= 0; i-- {
		if !outcomes[i].failed {
			break
		}
		if failingCmd == "" {
			failingCmd = outcomes[i].cmd
			streak = 1
		} else if outcomes[i].cmd == failingCmd {
			streak++
		} else {
			break
		}
	}
	m.ConsecutiveCmdFailures = streak
	m.FailingCommand = failingCmd
	return m
}

func userMarkdownStep(md string) map[string]any {
	return map[string]any{
		"systemMessage": map[string]any{
			"systemMessage": "",
			"metadata": map[string]any{
				"user_markdown": md,
			},
		},
	}
}

func runContextGuard(args []string) int {
	_, _, cfgPath := resolvePluginPaths()

	if len(args) > 0 {
		cfg, err := loadRawConfigMapStrict(cfgPath)
		if err != nil {
			return emitStructuredError(args[0], err.Error(), 1)
		}
		g, ok := cfg["guardrails"].(map[string]any)
		if !ok {
			g = map[string]any{
				"enabled":                    true,
				"context_warn_pcts":          []any{75.0, 90.0},
				"warn_session_usd":           2.0,
				"max_session_usd":            0.0,
				"max_identical_cmd_failures": 5.0,
			}
			cfg["guardrails"] = g
		}
		switch args[0] {
		case "--on":
			g["enabled"] = true
			if err := saveRawConfigMap(cfgPath, cfg); err != nil {
				return emitStructuredError("--on", err.Error(), 1)
			}
			fmt.Println("context guardrails: enabled")
			return 0
		case "--off":
			g["enabled"] = false
			if err := saveRawConfigMap(cfgPath, cfg); err != nil {
				return emitStructuredError("--off", err.Error(), 1)
			}
			fmt.Println("context guardrails: disabled")
			return 0
		case "--status":
			enabled := true
			if v, ok := g["enabled"].(bool); ok {
				enabled = v
			}
			state := "disabled"
			if enabled {
				state = "enabled"
			}
			fmt.Printf("context guardrails: %s\n", state)
			fmt.Printf("  context_warn_pcts:          %v\n", g["context_warn_pcts"])
			fmt.Printf("  warn_session_usd:           %v\n", g["warn_session_usd"])
			fmt.Printf("  max_session_usd:            %v\n", g["max_session_usd"])
			fmt.Printf("  max_identical_cmd_failures: %v\n", g["max_identical_cmd_failures"])
			return 0
		case "--detect-ttl":
			jsonOut := false
			for _, a := range args[1:] {
				if a == "--json" {
					jsonOut = true
				}
			}
			ttls, _ := g["kv_cache_ttl_seconds"].(map[string]any)
			if jsonOut {
				b, _ := json.MarshalIndent(map[string]any{"kv_cache_ttl_seconds": ttls}, "", "  ")
				fmt.Println(string(b))
				return 0
			}
			fmt.Println("=== Configured Per-Model KV Cache TTLs ===")
			for k, v := range ttls {
				fmt.Printf("  %-12s %vs\n", k, v)
			}
			return 0
		default:
			return emitStructuredError(args[0], "Usage: statusline context-guard [--on | --off | --status | --detect-ttl [--json]]", 1)
		}
	}

	// Hook mode (PreInvocation): clear chime waiting state and evaluate configured guardrails
	clearChimeWaitingState()
	cfg := loadRawConfigMap(cfgPath)

	raw, _ := io.ReadAll(os.Stdin)
	var payload map[string]any
	if len(bytes.TrimSpace(raw)) > 0 {
		_ = json.Unmarshal(raw, &payload)
	}

	injectSteps := []any{}
	terminationBehavior := ""

	if g, ok := cfg["guardrails"].(map[string]any); ok {
		enabled := true
		if v, ok := g["enabled"].(bool); ok {
			enabled = v
		}
		if enabled && payload != nil {
			// 1. Context percentage thresholds from config
			var warnPcts []float64
			if arr, ok := g["context_warn_pcts"].([]any); ok {
				for _, v := range arr {
					if f, ok := v.(float64); ok && f > 0 {
						warnPcts = append(warnPcts, f)
					}
				}
			}
			if len(warnPcts) == 0 {
				warnPcts = []float64{75, 90}
			}
			sort.Float64s(warnPcts)

			if cw, ok := payload["context_window"].(map[string]any); ok {
				if pct, ok := cw["used_percentage"].(float64); ok {
					highestCrossed := 0.0
					for _, th := range warnPcts {
						if pct >= th {
							highestCrossed = th
						}
					}
					if highestCrossed > 0 {
						injectSteps = append(injectSteps, userMarkdownStep(
							fmt.Sprintf("> **Context Notice** — Context usage is at `%.0f%%` (threshold `%.0f%%`). Consider running `/compact`.", pct, highestCrossed),
						))
					}
				}
			}

			// 2. Transcript-based spend & repeated-failure circuit breakers
			transcriptPath, _ := payload["transcriptPath"].(string)
			if transcriptPath == "" {
				transcriptPath, _ = payload["transcript_path"].(string)
			}
			metrics := inspectTranscriptForGuard(transcriptPath)
			if usd, ok := payload["total_usd"].(float64); ok && usd > metrics.TotalUSD {
				metrics.TotalUSD = usd
			}

			maxUSD, _ := g["max_session_usd"].(float64)
			warnUSD, _ := g["warn_session_usd"].(float64)
			maxFailures := int(0)
			if mf, ok := g["max_identical_cmd_failures"].(float64); ok {
				maxFailures = int(mf)
			}

			if maxUSD > 0 && metrics.TotalUSD >= maxUSD {
				terminationBehavior = "TERMINATE"
				injectSteps = append(injectSteps, userMarkdownStep(
					fmt.Sprintf("> **Session Spend Hard Cap** — Estimated spend `$%.2f` reached `max_session_usd` (`$%.2f`). Stopping turn.", metrics.TotalUSD, maxUSD),
				))
			} else if warnUSD > 0 && metrics.TotalUSD >= warnUSD {
				injectSteps = append(injectSteps, userMarkdownStep(
					fmt.Sprintf("> **Session Spend Notice** — Estimated spend reached `~$%.2f` (advisory threshold `$%.2f`).", metrics.TotalUSD, warnUSD),
				))
			}

			if maxFailures > 0 && metrics.ConsecutiveCmdFailures >= maxFailures {
				terminationBehavior = "TERMINATE"
				injectSteps = append(injectSteps, userMarkdownStep(
					fmt.Sprintf("> **Command Loop Circuit Breaker** — `%s` failed %d consecutive times (limit %d). Stopping turn.", metrics.FailingCommand, metrics.ConsecutiveCmdFailures, maxFailures),
				))
			}
		}
	}

	resp := map[string]any{
		"injectSteps":         injectSteps,
		"terminationBehavior": terminationBehavior,
	}
	b, _ := json.Marshal(resp)
	_, _ = os.Stdout.Write(b)
	return 0
}
