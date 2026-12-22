package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

func loadRawConfigMap(configPath string) map[string]any {
	m, err := loadRawConfigMapStrict(configPath)
	if err != nil {
		return map[string]any{}
	}
	return m
}

func loadRawConfigMapStrict(configPath string) (map[string]any, error) {
	raw, err := os.ReadFile(configPath)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]any{}, nil
		}
		return nil, fmt.Errorf("failed to read config %s: %w", configPath, err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("failed to parse config %s: %w", configPath, err)
	}
	if m == nil {
		m = map[string]any{}
	}
	return m, nil
}

func saveRawConfigMap(configPath string, cfg map[string]any) error {
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	dir := filepath.Dir(configPath)
	tmp, err := os.CreateTemp(dir, ".config-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(b); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return os.Rename(tmpPath, configPath)
}

func emitStructuredError(action, reason string, exitCode int) int {
	b, _ := json.Marshal(map[string]any{
		"status":    "error",
		"action":    action,
		"exit_code": exitCode,
		"reason":    reason,
	})
	fmt.Fprintln(os.Stderr, string(b))
	return exitCode
}

type rtkSettings struct {
	Enabled      bool
	SkipPatterns []string
}

func getRTKSettings(cfg map[string]any) rtkSettings {
	s := rtkSettings{Enabled: true}
	rtkMap, ok := cfg["rtk"].(map[string]any)
	if !ok {
		return s
	}
	if en, ok := rtkMap["enabled"].(bool); ok {
		s.Enabled = en
	}
	if pats, ok := rtkMap["skip_patterns"].([]any); ok {
		for _, p := range pats {
			if str, ok := p.(string); ok && str != "" {
				s.SkipPatterns = append(s.SkipPatterns, str)
			}
		}
	}
	return s
}

func shouldSkipRTKCommand(commandLine string, skipPatterns []string) bool {
	if strings.TrimSpace(commandLine) == "" {
		return true
	}
	for _, pat := range skipPatterns {
		re, err := regexp.Compile(pat)
		if err != nil {
			continue
		}
		if re.MatchString(commandLine) {
			return true
		}
	}
	return false
}

func rewriteCommandWithRTK(commandLine, rtkBin string) map[string]any {
	bin := rtkBin
	if bin == "" {
		var err error
		bin, err = exec.LookPath("rtk")
		if err != nil {
			return map[string]any{"action": "passthrough", "reason": "rtk not found on PATH"}
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "rewrite", "--", commandLine)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()

	exitCode := 0
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		} else {
			return map[string]any{"action": "passthrough", "reason": fmt.Sprintf("rtk rewrite error: %v", err)}
		}
	}

	out := strings.TrimSpace(stdout.String())
	errOut := strings.TrimSpace(stderr.String())

	switch exitCode {
	case 0, 3:
		if out != "" && out != strings.TrimSpace(commandLine) {
			return map[string]any{"action": "rewrite", "command": out, "exit_code": exitCode}
		}
		return map[string]any{"action": "passthrough", "reason": "unchanged", "exit_code": exitCode}
	case 1:
		return map[string]any{"action": "passthrough", "reason": "no rtk equivalent", "exit_code": 1}
	case 2:
		msg := out
		if msg == "" {
			msg = errOut
		}
		if msg != "" {
			return map[string]any{"action": "deny", "reason": msg, "exit_code": 2}
		}
		return map[string]any{"action": "passthrough", "reason": "deferred deny rule", "exit_code": 2}
	default:
		return map[string]any{"action": "passthrough", "reason": fmt.Sprintf("unexpected exit %d", exitCode)}
	}
}

func processRTKHookPayload(payload, cfg map[string]any, rtkBin string) map[string]any {
	settings := getRTKSettings(cfg)
	if !settings.Enabled {
		return map[string]any{"decision": "allow"}
	}
	toolCall, _ := payload["toolCall"].(map[string]any)
	toolName, _ := toolCall["name"].(string)
	if toolName != "" && !strings.EqualFold(toolName, "run_command") {
		return map[string]any{"decision": "allow"}
	}
	toolArgs, _ := toolCall["args"].(map[string]any)
	argKey := ""
	commandLine := ""
	for _, cand := range []string{"CommandLine", "command", "cmd"} {
		if v, ok := toolArgs[cand].(string); ok {
			argKey = cand
			commandLine = v
			break
		}
	}
	if argKey == "" || shouldSkipRTKCommand(commandLine, settings.SkipPatterns) {
		return map[string]any{"decision": "allow"}
	}
	res := rewriteCommandWithRTK(commandLine, rtkBin)
	switch res["action"] {
	case "rewrite":
		return map[string]any{
			"decision":  "allow",
			"overwrite": map[string]any{argKey: res["command"]},
		}
	case "deny":
		reason, _ := res["reason"].(string)
		if reason == "" {
			reason = "Blocked by RTK rule."
		}
		return map[string]any{"decision": "deny", "reason": reason}
	default:
		return map[string]any{"decision": "allow"}
	}
}

func runRTKRewrite(args []string) int {
	_, _, cfgPath := resolvePluginPaths()

	if len(args) > 0 {
		cfg, err := loadRawConfigMapStrict(cfgPath)
		if err != nil {
			return emitStructuredError(args[0], err.Error(), 1)
		}
		rtkMap, ok := cfg["rtk"].(map[string]any)
		if !ok {
			rtkMap = map[string]any{"enabled": true, "skip_patterns": []any{}}
			cfg["rtk"] = rtkMap
		}
		switch args[0] {
		case "--on":
			rtkMap["enabled"] = true
			if err := saveRawConfigMap(cfgPath, cfg); err != nil {
				return emitStructuredError("--on", err.Error(), 1)
			}
			fmt.Println("rtk auto-rewrite: enabled")
			return 0
		case "--off":
			rtkMap["enabled"] = false
			if err := saveRawConfigMap(cfgPath, cfg); err != nil {
				return emitStructuredError("--off", err.Error(), 1)
			}
			fmt.Println("rtk auto-rewrite: disabled")
			return 0
		case "--status":
			s := getRTKSettings(cfg)
			rtkBin, err := exec.LookPath("rtk")
			if err != nil {
				rtkBin = "NOT FOUND"
			}
			state := "disabled"
			if s.Enabled {
				state = "enabled"
			}
			fmt.Printf("rtk auto-rewrite: %s\n", state)
			fmt.Printf("  binary:        %s\n", rtkBin)
			fmt.Printf("  skip_patterns: %v\n", s.SkipPatterns)
			return 0
		case "--test":
			if len(args) < 2 {
				return emitStructuredError("--test", "Missing command string to test", 1)
			}
			sample := strings.Join(args[1:], " ")
			res := rewriteCommandWithRTK(sample, "")
			res["input"] = sample
			b, _ := json.MarshalIndent(res, "", "  ")
			fmt.Println(string(b))
			return 0
		default:
			return emitStructuredError(args[0], "Usage: statusline rtk-rewrite [--on | --off | --status | --test <cmd>]", 1)
		}
	}

	cfg := loadRawConfigMap(cfgPath)
	raw, _ := io.ReadAll(os.Stdin)
	var payload map[string]any
	if len(bytes.TrimSpace(raw)) > 0 {
		_ = json.Unmarshal(raw, &payload)
	}
	if payload == nil {
		payload = map[string]any{}
	}
	resp := processRTKHookPayload(payload, cfg, "")
	b, _ := json.Marshal(resp)
	_, _ = os.Stdout.Write(b)
	return 0
}
