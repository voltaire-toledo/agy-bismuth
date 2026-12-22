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
	"strings"
	"time"
)

type postEditSettings struct {
	Enabled            bool
	AutoFormat         bool
	TerraformValidate  bool
	DisabledExtensions map[string]bool
}

var prettierExts = map[string]bool{
	".ts": true, ".tsx": true, ".js": true, ".jsx": true,
	".css": true, ".html": true, ".yaml": true, ".yml": true,
}

func getPostEditSettings(cfg map[string]any) postEditSettings {
	s := postEditSettings{
		Enabled:            true,
		AutoFormat:         true,
		TerraformValidate:  true,
		DisabledExtensions: map[string]bool{},
	}
	pe, ok := cfg["post_edit"].(map[string]any)
	if !ok {
		return s
	}
	if v, ok := pe["enabled"].(bool); ok {
		s.Enabled = v
	}
	if v, ok := pe["auto_format"].(bool); ok {
		s.AutoFormat = v
	}
	if v, ok := pe["terraform_validate"].(bool); ok {
		s.TerraformValidate = v
	}
	if arr, ok := pe["disabled_extensions"].([]any); ok {
		for _, item := range arr {
			if ext, ok := item.(string); ok {
				s.DisabledExtensions[strings.ToLower(ext)] = true
			}
		}
	}
	return s
}

func runExternalToolCtx(ctx context.Context, cmdArgs []string, dir string) (int, string, string) {
	cmd := exec.CommandContext(ctx, cmdArgs[0], cmdArgs[1:]...)
	if dir != "" {
		cmd.Dir = dir
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	rc := 0
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			rc = exitErr.ExitCode()
		} else {
			return -1, "", err.Error()
		}
	}
	return rc, strings.TrimSpace(stdout.String()), strings.TrimSpace(stderr.String())
}

func runExternalTool(cmdArgs []string, dir string, timeout time.Duration) (int, string, string) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return runExternalToolCtx(ctx, cmdArgs, dir)
}

func validatePostEditFile(path string, settings postEditSettings) (actions []string, errs []string) {
	if !settings.Enabled || path == "" {
		return nil, nil
	}
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return nil, nil
	}
	ext := strings.ToLower(filepath.Ext(path))
	if settings.DisabledExtensions[ext] {
		return nil, nil
	}

	switch {
	case ext == ".json":
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, []string{fmt.Sprintf("Failed to read JSON file: %v", err)}
		}
		var tmp any
		if err := json.Unmarshal(raw, &tmp); err != nil {
			return nil, []string{fmt.Sprintf("JSON syntax error: %v", err)}
		}
	case ext == ".go":
		if gofmt, err := exec.LookPath("gofmt"); err == nil {
			flag := "-e"
			if settings.AutoFormat {
				flag = "-w"
			}
			rc, _, stderr := runExternalTool([]string{gofmt, flag, path}, "", 5*time.Second)
			if rc != 0 && stderr != "" {
				errs = append(errs, "gofmt syntax error:\n"+stderr)
			} else if rc == 0 && settings.AutoFormat {
				actions = append(actions, "gofmt")
			}
		}
	case ext == ".py":
		if settings.AutoFormat {
			if ruff, err := exec.LookPath("ruff"); err == nil {
				rc, _, _ := runExternalTool([]string{ruff, "format", "--quiet", path}, "", 5*time.Second)
				if rc == 0 {
					actions = append(actions, "ruff format")
				}
			}
		}
		if py, err := exec.LookPath("python3"); err == nil {
			rc, _, stderr := runExternalTool([]string{py, "-m", "py_compile", path}, "", 5*time.Second)
			if rc != 0 && stderr != "" {
				errs = append(errs, "Python syntax error:\n"+stderr)
			}
		} else if py, err := exec.LookPath("python"); err == nil {
			rc, _, stderr := runExternalTool([]string{py, "-m", "py_compile", path}, "", 5*time.Second)
			if rc != 0 && stderr != "" {
				errs = append(errs, "Python syntax error:\n"+stderr)
			}
		}
	case ext == ".tf" || ext == ".tfvars":
		tfBin, err := exec.LookPath("tofu")
		if err != nil {
			tfBin, err = exec.LookPath("terraform")
		}
		if err == nil {
			// Single shared 12s deadline across fmt + validate to stay within hooks.json 15s budget
			tfCtx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			defer cancel()
			toolName := filepath.Base(tfBin)
			if settings.AutoFormat {
				rc, stdout, stderr := runExternalToolCtx(tfCtx, []string{tfBin, "fmt", "-no-color", path}, "")
				if rc != 0 {
					detail := stderr
					if detail == "" {
						detail = stdout
					}
					errs = append(errs, fmt.Sprintf("%s fmt syntax error:\n%s", toolName, detail))
					return actions, errs
				}
				actions = append(actions, toolName+" fmt")
			}
			if settings.TerraformValidate && ext == ".tf" {
				tfDir := filepath.Dir(path)
				if st, err := os.Stat(filepath.Join(tfDir, ".terraform")); err == nil && st.IsDir() {
					rc, stdout, stderr := runExternalToolCtx(tfCtx, []string{tfBin, "-chdir=" + tfDir, "validate", "-json", "-no-color"}, "")
					var parsed map[string]any
					if stdout != "" && json.Unmarshal([]byte(stdout), &parsed) == nil {
						actions = append(actions, toolName+" validate")
						if valid, ok := parsed["valid"].(bool); ok && !valid {
							errs = append(errs, fmt.Sprintf("%s validate failed", toolName))
						}
					} else if rc != 0 {
						detail := stderr
						if detail == "" {
							detail = stdout
						}
						errs = append(errs, fmt.Sprintf("%s validate failed:\n%s", toolName, detail))
					}
				}
			}
		}
	case prettierExts[ext]:
		if settings.AutoFormat {
			if prettier, err := exec.LookPath("prettier"); err == nil {
				rc, _, stderr := runExternalTool([]string{prettier, "--write", "--log-level", "error", path}, "", 8*time.Second)
				if rc != 0 && stderr != "" {
					errs = append(errs, "prettier error:\n"+stderr)
				} else if rc == 0 {
					actions = append(actions, "prettier")
				}
			}
		}
	}
	return actions, errs
}

func processPostEditPayload(payload, cfg map[string]any) map[string]any {
	settings := getPostEditSettings(cfg)
	if !settings.Enabled {
		return map[string]any{}
	}
	toolCall, _ := payload["toolCall"].(map[string]any)
	args, _ := toolCall["args"].(map[string]any)
	filePath := ""
	for _, k := range []string{"Path", "path", "TargetFile", "file_path"} {
		if v, ok := args[k].(string); ok && v != "" {
			filePath = v
			break
		}
	}
	if filePath == "" {
		return map[string]any{}
	}
	_, errs := validatePostEditFile(filePath, settings)
	if len(errs) == 0 {
		return map[string]any{}
	}
	return map[string]any{
		"overwriteResult": fmt.Sprintf("[post-edit-validator] Issues detected in %s:\n%s", filePath, strings.Join(errs, "\n")),
	}
}

func runPostEditCheck(args []string) int {
	_, _, cfgPath := resolvePluginPaths()

	if len(args) > 0 {
		cfg, err := loadRawConfigMapStrict(cfgPath)
		if err != nil {
			return emitStructuredError(args[0], err.Error(), 1)
		}
		pe, ok := cfg["post_edit"].(map[string]any)
		if !ok {
			pe = map[string]any{"enabled": true, "auto_format": true, "terraform_validate": true, "disabled_extensions": []any{}}
			cfg["post_edit"] = pe
		}
		switch args[0] {
		case "--on":
			pe["enabled"] = true
			if err := saveRawConfigMap(cfgPath, cfg); err != nil {
				return emitStructuredError("--on", err.Error(), 1)
			}
			fmt.Println("post-edit validator: enabled")
			return 0
		case "--off":
			pe["enabled"] = false
			if err := saveRawConfigMap(cfgPath, cfg); err != nil {
				return emitStructuredError("--off", err.Error(), 1)
			}
			fmt.Println("post-edit validator: disabled")
			return 0
		case "--status":
			s := getPostEditSettings(cfg)
			state := "disabled"
			if s.Enabled {
				state = "enabled"
			}
			fmt.Printf("post-edit validator: %s\n", state)
			fmt.Printf("  auto_format:        %v\n", s.AutoFormat)
			fmt.Printf("  terraform_validate: %v\n", s.TerraformValidate)
			return 0
		case "--check":
			if len(args) < 2 {
				return emitStructuredError("--check", "Missing file path to check", 1)
			}
			s := getPostEditSettings(cfg)
			actions, errs := validatePostEditFile(args[1], s)
			status := "ok"
			if len(errs) > 0 {
				status = "error"
			}
			b, _ := json.MarshalIndent(map[string]any{
				"file":    args[1],
				"status":  status,
				"actions": actions,
				"errors":  errs,
			}, "", "  ")
			fmt.Println(string(b))
			if len(errs) > 0 {
				return 1
			}
			return 0
		default:
			return emitStructuredError(args[0], "Usage: statusline post-edit [--on | --off | --status | --check <file>]", 1)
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
	resp := processPostEditPayload(payload, cfg)
	b, _ := json.Marshal(resp)
	_, _ = os.Stdout.Write(b)
	return 0
}
