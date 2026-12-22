package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
)

func buildTestBinary(t *testing.T, version string) string {
	t.Helper()
	binName := "statusline"
	if runtime.GOOS == "windows" {
		binName += ".exe"
	}
	binPath := filepath.Join(t.TempDir(), binName)
	ldflags := "-s -w -X main.version=" + version
	cmd := exec.Command("go", "build", "-ldflags="+ldflags, "-o", binPath, ".")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("failed to build test binary: %v\n%s", err, string(out))
	}
	return binPath
}

func runCLI(t *testing.T, binPath, workDir, stdin string, envExtra []string, args ...string) (string, string, int) {
	t.Helper()
	cmd := exec.Command(binPath, args...)
	if workDir != "" {
		cmd.Dir = workDir
	}
	cmd.Stdin = strings.NewReader(stdin)

	// Isolate HOME, USERPROFILE, and PLUGIN_ROOT so CLI tests never touch real user state
	isoHome := t.TempDir()
	env := append(os.Environ(),
		"HOME="+isoHome,
		"USERPROFILE="+isoHome,
		"PLUGIN_ROOT="+filepath.Join(isoHome, "plugin"),
	)
	if len(envExtra) > 0 {
		env = append(env, envExtra...)
	}
	cmd.Env = env

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	exitCode := 0
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		} else {
			t.Fatalf("failed to execute binary %v: %v", args, err)
		}
	}
	return stdout.String(), stderr.String(), exitCode
}

func TestCLIVersionFlags(t *testing.T) {
	const testVer = "9.9.9-ci"
	bin := buildTestBinary(t, testVer)

	cases := []struct {
		name string
		args []string
	}{
		{name: "short -v", args: []string{"-v"}},
		{name: "long --version", args: []string{"--version"}},
		{name: "version before help", args: []string{"--version", "--help"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stdout, stderr, code := runCLI(t, bin, "", "", nil, tc.args...)
			if code != 0 {
				t.Fatalf("expected exit 0, got %d (stderr=%q)", code, stderr)
			}
			if !strings.Contains(stdout, testVer) {
				t.Errorf("expected version %q in stdout, got %q", testVer, stdout)
			}
			if stderr != "" {
				t.Errorf("expected empty stderr, got %q", stderr)
			}
		})
	}
}

func TestCLIHelpFlags(t *testing.T) {
	const testVer = "9.9.9-ci"
	bin := buildTestBinary(t, testVer)

	requiredSnippets := []string{
		"agy-bismuth statusline (" + testVer + ")",
		"Usage:",
		"-h, --help",
		"-v, --version",
		"--gen-config",
		"--force",
	}

	for _, flag := range []string{"-h", "--help"} {
		t.Run(flag, func(t *testing.T) {
			stdout, stderr, code := runCLI(t, bin, "", "", nil, flag)
			if code != 0 {
				t.Fatalf("expected exit 0, got %d (stderr=%q)", code, stderr)
			}
			for _, want := range requiredSnippets {
				if !strings.Contains(stdout, want) {
					t.Errorf("help output missing %q\nfull output:\n%s", want, stdout)
				}
			}
			if stderr != "" {
				t.Errorf("expected empty stderr, got %q", stderr)
			}
		})
	}
}

func TestCLIGenConfigPermutations(t *testing.T) {
	bin := buildTestBinary(t, "9.9.9-ci")

	requiredTopLevelKeys := []string{
		"cache", "context", "model", "separator",
		"quota_5h", "quota_weekly", "cost", "workspace",
		"permissions", "chime", "notifications", "rtk",
		"post_edit", "guardrails",
	}

	validateGeneratedJSON := func(t *testing.T, path string) {
		t.Helper()
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("failed to read generated config %s: %v", path, err)
		}
		var parsed map[string]any
		if err := json.Unmarshal(raw, &parsed); err != nil {
			t.Fatalf("generated config %s is invalid JSON: %v", path, err)
		}
		for _, k := range requiredTopLevelKeys {
			if _, ok := parsed[k]; !ok {
				t.Errorf("generated config %s missing top-level key %q", path, k)
			}
		}
	}

	t.Run("default filename in cwd", func(t *testing.T) {
		dir := t.TempDir()
		stdout, stderr, code := runCLI(t, bin, dir, "", nil, "--gen-config")
		if code != 0 {
			t.Fatalf("expected exit 0, got %d (stderr=%q)", code, stderr)
		}
		if !strings.Contains(stdout, "configuration.json") {
			t.Errorf("expected confirmation mentioning configuration.json, got %q", stdout)
		}
		validateGeneratedJSON(t, filepath.Join(dir, "configuration.json"))
	})

	t.Run("custom output path", func(t *testing.T) {
		dir := t.TempDir()
		outPath := filepath.Join(dir, "custom.json")
		stdout, stderr, code := runCLI(t, bin, dir, "", nil, "--gen-config", outPath)
		if code != 0 {
			t.Fatalf("expected exit 0, got %d (stderr=%q)", code, stderr)
		}
		if !strings.Contains(stdout, outPath) {
			t.Errorf("expected confirmation mentioning %q, got %q", outPath, stdout)
		}
		validateGeneratedJSON(t, outPath)
	})

	t.Run("refuses overwrite without --force", func(t *testing.T) {
		dir := t.TempDir()
		outPath := filepath.Join(dir, "configuration.json")
		sentinel := `{"sentinel": true}`
		if err := os.WriteFile(outPath, []byte(sentinel), 0o644); err != nil {
			t.Fatal(err)
		}

		_, stderr, code := runCLI(t, bin, dir, "", nil, "--gen-config")
		if code == 0 {
			t.Fatalf("expected non-zero exit when file exists without --force")
		}
		if !strings.Contains(stderr, "already exists") {
			t.Errorf("expected 'already exists' error in stderr, got %q", stderr)
		}
		after, err := os.ReadFile(outPath)
		if err != nil {
			t.Fatal(err)
		}
		if string(after) != sentinel {
			t.Errorf("existing file was modified without --force: got %q", string(after))
		}
	})

	t.Run("overwrites with --force after path", func(t *testing.T) {
		dir := t.TempDir()
		outPath := filepath.Join(dir, "custom.json")
		if err := os.WriteFile(outPath, []byte(`{"old": 1}`), 0o644); err != nil {
			t.Fatal(err)
		}

		_, stderr, code := runCLI(t, bin, dir, "", nil, "--gen-config", outPath, "--force")
		if code != 0 {
			t.Fatalf("expected exit 0 with --force, got %d (stderr=%q)", code, stderr)
		}
		validateGeneratedJSON(t, outPath)
	})

	t.Run("overwrites with --force before --gen-config", func(t *testing.T) {
		dir := t.TempDir()
		outPath := filepath.Join(dir, "configuration.json")
		if err := os.WriteFile(outPath, []byte(`{"old": 1}`), 0o644); err != nil {
			t.Fatal(err)
		}

		_, stderr, code := runCLI(t, bin, dir, "", nil, "--force", "--gen-config")
		if code != 0 {
			t.Fatalf("expected exit 0 with --force before --gen-config, got %d (stderr=%q)", code, stderr)
		}
		validateGeneratedJSON(t, outPath)
	})

	t.Run("graceful error on missing parent directory", func(t *testing.T) {
		badPath := filepath.Join(t.TempDir(), "no-such-dir", "nested", "configuration.json")
		_, stderr, code := runCLI(t, bin, "", "", nil, "--gen-config", badPath)
		if code == 0 {
			t.Fatalf("expected non-zero exit for missing parent directory")
		}
		if !strings.Contains(stderr, "Error:") {
			t.Errorf("expected graceful 'Error:' message in stderr, got %q", stderr)
		}
	})
}

func TestCLIStatuslineStdinPermutations(t *testing.T) {
	bin := buildTestBinary(t, "9.9.9-ci")

	validPayload := `{
		"workspace": {"current_dir": "D:\\QODE\\antigravity-plugin.vth-mix"},
		"model": {"display_name": "Gemini 4 Neon (Low)"},
		"context_window": {
			"used_percentage": 42,
			"context_window_size": 1000000,
			"current_usage": {"input_tokens": 20000, "cache_read_input_tokens": 18000}
		}
	}`

	t.Run("valid payload across responsive widths", func(t *testing.T) {
		for _, cols := range []string{"160", "100", "60"} {
			t.Run("COLUMNS="+cols, func(t *testing.T) {
				stdout, stderr, code := runCLI(t, bin, "", validPayload, []string{"COLUMNS=" + cols})
				if code != 0 {
					t.Fatalf("expected exit 0, got %d (stderr=%q)", code, stderr)
				}
				if stdout == "" {
					t.Fatalf("expected non-empty rendered statusline for COLUMNS=%s", cols)
				}
				if !strings.Contains(stdout, "\x1b[") {
					t.Errorf("expected ANSI escape sequences in output, got %q", stdout)
				}
			})
		}
	})

	t.Run("empty stdin exits gracefully", func(t *testing.T) {
		stdout, stderr, code := runCLI(t, bin, "", "", nil)
		if code != 0 {
			t.Fatalf("expected exit 0 on empty stdin, got %d (stderr=%q)", code, stderr)
		}
		if stdout != "" {
			t.Errorf("expected empty stdout on empty stdin, got %q", stdout)
		}
	})

	t.Run("malformed JSON exits gracefully without panic", func(t *testing.T) {
		_, stderr, code := runCLI(t, bin, "", "{not-valid-json", nil)
		if code != 0 {
			t.Fatalf("expected graceful exit 0 on malformed JSON, got %d (stderr=%q)", code, stderr)
		}
		if strings.Contains(stderr, "panic") {
			t.Errorf("unexpected panic in stderr: %q", stderr)
		}
	})

	t.Run("minimal empty JSON object exits gracefully", func(t *testing.T) {
		_, stderr, code := runCLI(t, bin, "", "{}", nil)
		if code != 0 {
			t.Fatalf("expected exit 0 on '{}', got %d (stderr=%q)", code, stderr)
		}
		if strings.Contains(stderr, "panic") {
			t.Errorf("unexpected panic in stderr: %q", stderr)
		}
	})
}

func TestChimeIndicatorStates(t *testing.T) {
	enabled := true
	disabled := false

	cfg := loadConfig()
	cfg.Chime.ShowInStatusline = true
	cfg.Chime.Position = "first"
	cfg.Chime.IconEnabled = "\uf0f3"
	cfg.Chime.IconDisabled = "\uf1f6"
	cfg.Chime.IconWaiting = "\U000f116b"

	payload := `{"workspace":{"current_dir":"D:\\QODE\\antigravity-plugin.vth-mix"},"model":{"display_name":"Gemini 4 Neon (Low)"}}`

	// Disabled state
	cfg.Chime.Enabled = &disabled
	outDisabled, _ := renderStatusline(payload, cfg)
	if !strings.Contains(outDisabled, "\uf1f6") {
		t.Errorf("expected disabled bell icon (\\uf1f6) in statusline, got %q", outDisabled)
	}

	// Enabled state (first character after title escape)
	cfg.Chime.Enabled = &enabled
	outEnabled, _ := renderStatusline(payload, cfg)
	if !strings.Contains(outEnabled, "\uf0f3") && !strings.Contains(outEnabled, "\U000f116b") {
		t.Errorf("expected enabled/waiting bell icon in statusline, got %q", outEnabled)
	}
	// Verify chime appears before workspace folder icon
	bellIdx := strings.Index(outEnabled, "\uf0f3")
	if bellIdx < 0 {
		bellIdx = strings.Index(outEnabled, "\U000f116b")
	}
	folderIdx := strings.Index(outEnabled, "\uf07c")
	if bellIdx < 0 || folderIdx < 0 || bellIdx > folderIdx {
		t.Errorf("expected chime icon before workspace folder icon (bell=%d, folder=%d)", bellIdx, folderIdx)
	}
}

func TestInferredEffectiveContextLimit(t *testing.T) {
	cfg := loadConfig()
	// Real agy payload where context_window_size=1048576 (1M) but used_percentage is computed against 512000 (512k)
	payload := `{
		"workspace": {"current_dir": "D:\\QODE\\antigravity-plugin.vth-mix"},
		"model": {"display_name": "Gemini Neon (Low)"},
		"context_window": {
			"total_input_tokens": 109836,
			"context_window_size": 1048576,
			"used_percentage": 21.45234375
		},
		"terminal_width": 160
	}`
	out, _ := renderStatusline(payload, cfg)
	plain := reAnsi.ReplaceAllString(out, "")
	if !strings.Contains(plain, "110k/512k") {
		t.Errorf("expected inferred effective limit 110k/512k, got: %q", plain)
	}
}

func TestCLISubcommandsAndGracefulErrors(t *testing.T) {
	bin := buildTestBinary(t, "9.9.9-ci")
	tmpDir := t.TempDir()

	// Unknown flag returns exit 2 gracefully
	t.Run("unknown flag exits 2 gracefully", func(t *testing.T) {
		_, stderr, code := runCLI(t, bin, tmpDir, "", nil, "--does-not-exist")
		if code != 2 {
			t.Fatalf("expected exit 2, got %d (stderr=%q)", code, stderr)
		}
		if !strings.Contains(stderr, "unknown command or flag") {
			t.Errorf("expected unknown flag message, got %q", stderr)
		}
	})

	// rtk-rewrite hook mode & error handling
	t.Run("rtk-rewrite hook mode", func(t *testing.T) {
		payload := `{"toolCall":{"name":"run_command","args":{"CommandLine":"echo hello"}}}`
		stdout, stderr, code := runCLI(t, bin, tmpDir, payload, nil, "rtk-rewrite")
		if code != 0 {
			t.Fatalf("expected exit 0, got %d (stderr=%q)", code, stderr)
		}
		if !strings.Contains(stdout, `"decision":"allow"`) {
			t.Errorf("expected allow decision, got %q", stdout)
		}
	})
	t.Run("rtk-rewrite missing --test arg errors gracefully", func(t *testing.T) {
		_, stderr, code := runCLI(t, bin, tmpDir, "", nil, "rtk-rewrite", "--test")
		if code == 0 || !strings.Contains(stderr, `"status":"error"`) {
			t.Errorf("expected structured error, code=%d stderr=%q", code, stderr)
		}
	})

	// post-edit valid & invalid JSON
	t.Run("post-edit valid and invalid JSON", func(t *testing.T) {
		goodJSON := filepath.Join(tmpDir, "good.json")
		badJSON := filepath.Join(tmpDir, "bad.json")
		_ = os.WriteFile(goodJSON, []byte(`{"ok":true}`), 0o644)
		_ = os.WriteFile(badJSON, []byte(`{"bad":`), 0o644)

		stdout, _, code := runCLI(t, bin, tmpDir, "", nil, "post-edit", "--check", goodJSON)
		if code != 0 || !strings.Contains(stdout, `"status": "ok"`) {
			t.Errorf("expected ok for good.json, code=%d out=%q", code, stdout)
		}

		stdout, _, code = runCLI(t, bin, tmpDir, "", nil, "post-edit", "--check", badJSON)
		if code == 0 || !strings.Contains(stdout, `"status": "error"`) {
			t.Errorf("expected error for bad.json, code=%d out=%q", code, stdout)
		}
	})

	// context-guard hook contract & --status
	t.Run("context-guard hook contract", func(t *testing.T) {
		stdout, stderr, code := runCLI(t, bin, tmpDir, `{"context_window":{"used_percentage":92}}`, nil, "context-guard")
		if code != 0 {
			t.Fatalf("expected exit 0, got %d (stderr=%q)", code, stderr)
		}
		if !strings.Contains(stdout, `"injectSteps"`) {
			t.Errorf("expected injectSteps in PreInvocation response, got %q", stdout)
		}
	})

	// notify dry-run hook contract
	t.Run("notify dry-run Stop and PreToolUse", func(t *testing.T) {
		stdout, stderr, code := runCLI(t, bin, tmpDir, `{"hookEventName":"PreToolUse","toolCall":{"name":"ask_question"}}`, []string{"VT_CHIME_DRY_RUN=1"}, "notify")
		if code != 0 || !strings.Contains(stdout, `"decision":"allow"`) {
			t.Errorf("expected allow for PreToolUse ask_question, code=%d out=%q stderr=%q", code, stdout, stderr)
		}
	})

	// insights json/md/html & invalid format error
	t.Run("insights formats and graceful error", func(t *testing.T) {
		emptyBrain := filepath.Join(tmpDir, "brain")
		_ = os.MkdirAll(emptyBrain, 0o755)
		stdout, stderr, code := runCLI(t, bin, tmpDir, "", nil, "insights", "--days", "7", "--format", "json", "--brain-dir", emptyBrain)
		if code != 0 || !strings.Contains(stdout, `"days": 7`) {
			t.Errorf("expected json insights output, code=%d out=%q stderr=%q", code, stdout, stderr)
		}
		_, stderr, code = runCLI(t, bin, tmpDir, "", nil, "insights", "--format", "invalid")
		if code == 0 || !strings.Contains(stderr, `"status":"error"`) {
			t.Errorf("expected structured error for invalid format, code=%d stderr=%q", code, stderr)
		}
	})

	// configure-chime --status & health
	t.Run("configure-chime --status and health", func(t *testing.T) {
		stdout, stderr, code := runCLI(t, bin, tmpDir, "", nil, "configure-chime", "--status")
		if code != 0 || !strings.Contains(stdout, "Chime enabled:") {
			t.Errorf("expected configure-chime status, code=%d out=%q stderr=%q", code, stdout, stderr)
		}
		stdout, _, code = runCLI(t, bin, tmpDir, "", nil, "health")
		if !strings.Contains(stdout, "Health Check (Go)") {
			t.Errorf("expected health check output, code=%d out=%q", code, stdout)
		}
	})
}

func TestCodeReviewRegressions(t *testing.T) {
	bin := buildTestBinary(t, "9.9.9-ci")

	t.Run("context-guard enforces configured thresholds, spend cap, and cmd loop breaker", func(t *testing.T) {
		pluginDir := t.TempDir()
		scriptsDir := filepath.Join(pluginDir, "scripts")
		_ = os.MkdirAll(scriptsDir, 0o755)
		cfgJSON := `{"guardrails":{"enabled":true,"context_warn_pcts":[60,90],"warn_session_usd":1.0,"max_session_usd":2.5,"max_identical_cmd_failures":3}}`
		_ = os.WriteFile(filepath.Join(scriptsDir, "config.json"), []byte(cfgJSON), 0o644)

		transcriptPath := filepath.Join(pluginDir, "transcript.jsonl")
		lines := strings.Join([]string{
			`{"type":"PLANNER_RESPONSE","total_usd":3.0}`,
			`{"type":"TOOL_RESULT","command":"go test","exit_code":1}`,
			`{"type":"TOOL_RESULT","command":"go test","exit_code":1}`,
			`{"type":"TOOL_RESULT","command":"go test","exit_code":1}`,
		}, "\n") + "\n"
		_ = os.WriteFile(transcriptPath, []byte(lines), 0o644)

		payload, _ := json.Marshal(map[string]any{
			"context_window": map[string]any{"used_percentage": 65.0},
			"transcriptPath": transcriptPath,
		})
		stdout, stderr, code := runCLI(t, bin, pluginDir, string(payload), []string{"PLUGIN_ROOT=" + pluginDir}, "context-guard")
		if code != 0 {
			t.Fatalf("expected exit 0, got %d (stderr=%q)", code, stderr)
		}
		if !strings.Contains(stdout, `"terminationBehavior":"TERMINATE"`) {
			t.Errorf("expected TERMINATE for spend cap / loop breaker, got %q", stdout)
		}
		if !strings.Contains(stdout, "threshold `60%`") {
			t.Errorf("expected configured 60%% threshold warning, got %q", stdout)
		}
	})

	t.Run("notify delivers webhook synchronously before exit and redacts URL in --status", func(t *testing.T) {
		var received atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			received.Add(1)
			w.WriteHeader(http.StatusOK)
		}))
		defer srv.Close()

		pluginDir := t.TempDir()
		scriptsDir := filepath.Join(pluginDir, "scripts")
		_ = os.MkdirAll(scriptsDir, 0o755)
		secretURL := srv.URL + "/hooks/super-secret-token-123"
		cfgJSON := `{"chime":{"enabled":false},"notifications":{"desktop_enabled":false,"webhook_url":"` + secretURL + `"}}`
		_ = os.WriteFile(filepath.Join(scriptsDir, "config.json"), []byte(cfgJSON), 0o644)

		// 1. Verify --status redacts the secret path
		stdout, stderr, code := runCLI(t, bin, pluginDir, "", []string{"PLUGIN_ROOT=" + pluginDir}, "notify", "--status")
		if code != 0 {
			t.Fatalf("notify --status failed: code=%d stderr=%q", code, stderr)
		}
		if strings.Contains(stdout, "super-secret-token-123") {
			t.Errorf("webhook secret leaked in --status output: %q", stdout)
		}

		// 2. Verify webhook is delivered before process exits
		_, stderr, code = runCLI(t, bin, pluginDir, `{"hookEventName":"Stop","terminationReason":"NO_TOOL_CALL","fullyIdle":true}`, []string{"PLUGIN_ROOT=" + pluginDir}, "notify")
		if code != 0 {
			t.Fatalf("notify hook failed: code=%d stderr=%q", code, stderr)
		}
		if received.Load() != 1 {
			t.Errorf("expected webhook server to receive 1 request before exit, got %d", received.Load())
		}
	})

	t.Run("malformed config is not overwritten by toggle", func(t *testing.T) {
		pluginDir := t.TempDir()
		scriptsDir := filepath.Join(pluginDir, "scripts")
		_ = os.MkdirAll(scriptsDir, 0o755)
		cfgPath := filepath.Join(scriptsDir, "config.json")
		_ = os.WriteFile(cfgPath, []byte(`{corrupt-json`), 0o644)

		_, stderr, code := runCLI(t, bin, pluginDir, "", []string{"PLUGIN_ROOT=" + pluginDir}, "rtk-rewrite", "--on")
		if code == 0 || !strings.Contains(stderr, "failed to parse config") {
			t.Errorf("expected parse error refusing overwrite, code=%d stderr=%q", code, stderr)
		}
		after, _ := os.ReadFile(cfgPath)
		if string(after) != `{corrupt-json` {
			t.Errorf("corrupt config was overwritten: %q", string(after))
		}
	})

	t.Run("insights parses legacy top-level token fields", func(t *testing.T) {
		brainDir := t.TempDir()
		convDir := filepath.Join(brainDir, "conv-1")
		_ = os.MkdirAll(convDir, 0o755)
		transcript := `{"type":"PLANNER_RESPONSE","model":"gemini-4-neon","input_tokens":1000,"cache_read_tokens":4000,"output_tokens":200}` + "\n"
		_ = os.WriteFile(filepath.Join(convDir, "transcript.jsonl"), []byte(transcript), 0o644)

		stdout, stderr, code := runCLI(t, bin, brainDir, "", nil, "insights", "--days", "7", "--format", "json", "--brain-dir", brainDir)
		if code != 0 {
			t.Fatalf("insights failed: code=%d stderr=%q", code, stderr)
		}
		if !strings.Contains(stdout, `"total_input_tokens": 1000`) || !strings.Contains(stdout, `"total_cached_tokens": 4000`) {
			t.Errorf("expected legacy top-level tokens to be counted, got:\n%s", stdout)
		}
	})

	t.Run("terminal title strips control characters", func(t *testing.T) {
		if got := sanitizeTerminalTitle("repo\x1b]0;pwn\x07name\n"); got != "repo]0;pwnname" {
			t.Errorf("unexpected sanitized title: %q", got)
		}
	})
}
