package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

func setChimeWaitingState(eventKind string) {
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	statePath := filepath.Join(home, ".gemini", "antigravity-cli", ".chime_state.json")
	_ = os.MkdirAll(filepath.Dir(statePath), 0o755)
	b, _ := json.Marshal(map[string]any{"waiting": true, "event": eventKind})
	_ = os.WriteFile(statePath, b, 0o600)
}

func playChimeSound(soundPath string) {
	if soundPath == "" {
		return
	}
	if _, err := os.Stat(soundPath); err != nil {
		return
	}
	switch runtime.GOOS {
	case "windows":
		escaped := strings.ReplaceAll(soundPath, "'", "''")
		cmd := exec.Command("powershell", "-NoProfile", "-WindowStyle", "Hidden", "-Command",
			fmt.Sprintf("(New-Object Media.SoundPlayer '%s').PlaySync()", escaped))
		_ = cmd.Start()
	case "darwin":
		_ = exec.Command("afplay", soundPath).Start()
	default:
		if bin, err := exec.LookPath("paplay"); err == nil {
			_ = exec.Command(bin, soundPath).Start()
		} else if bin, err := exec.LookPath("aplay"); err == nil {
			_ = exec.Command(bin, "-q", soundPath).Start()
		}
	}
}

func sendDesktopToast(title, message string) {
	switch runtime.GOOS {
	case "darwin":
		script := fmt.Sprintf(`display notification %q with title %q`, message, title)
		_ = exec.Command("osascript", "-e", script).Start()
	case "linux":
		if bin, err := exec.LookPath("notify-send"); err == nil {
			_ = exec.Command(bin, title, message).Start()
		}
	case "windows":
		// Lightweight non-blocking BurntToast / balloon fallback omitted unless needed
	}
}

func resolveSoundAbs(pluginRoot, val string) string {
	v := strings.TrimSpace(val)
	if v == "" || strings.EqualFold(v, "none") || strings.EqualFold(v, "off") || strings.EqualFold(v, "mute") {
		return ""
	}
	if filepath.IsAbs(v) {
		return v
	}
	return filepath.Join(pluginRoot, v)
}

func redactWebhookURL(rawURL string) string {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return "disabled"
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "[redacted]"
	}
	return fmt.Sprintf("%s://%s/***", u.Scheme, u.Host)
}

func sendWebhookAlert(webhookURL, eventKind, title, message string) error {
	if webhookURL == "" {
		return nil
	}
	body, _ := json.Marshal(map[string]any{
		"event":   eventKind,
		"title":   title,
		"message": message,
		"content": fmt.Sprintf("**%s**: %s", title, message),
	})
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Post(webhookURL, "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return nil
}

func runNotifyDone(args []string) int {
	_, pluginRoot, cfgPath := resolvePluginPaths()

	if len(args) > 0 {
		cfg, err := loadRawConfigMapStrict(cfgPath)
		if err != nil {
			return emitStructuredError(args[0], err.Error(), 1)
		}
		chimeMap, ok := cfg["chime"].(map[string]any)
		if !ok {
			chimeMap = map[string]any{"enabled": true, "done_sound": "assets/sounds/chime.wav", "question_sound": "assets/sounds/quick-ping.wav"}
			cfg["chime"] = chimeMap
		}
		notifMap, ok := cfg["notifications"].(map[string]any)
		if !ok {
			notifMap = map[string]any{"desktop_enabled": true, "webhook_url": "", "webhook_format": "auto"}
			cfg["notifications"] = notifMap
		}

		switch args[0] {
		case "--on":
			chimeMap["enabled"] = true
			if err := saveRawConfigMap(cfgPath, cfg); err != nil {
				return emitStructuredError("--on", err.Error(), 1)
			}
			fmt.Println("chime: enabled")
			return 0
		case "--off":
			chimeMap["enabled"] = false
			if err := saveRawConfigMap(cfgPath, cfg); err != nil {
				return emitStructuredError("--off", err.Error(), 1)
			}
			fmt.Println("chime: disabled")
			return 0
		case "--desktop-on":
			notifMap["desktop_enabled"] = true
			if err := saveRawConfigMap(cfgPath, cfg); err != nil {
				return emitStructuredError("--desktop-on", err.Error(), 1)
			}
			fmt.Println("desktop notifications: enabled")
			return 0
		case "--desktop-off":
			notifMap["desktop_enabled"] = false
			if err := saveRawConfigMap(cfgPath, cfg); err != nil {
				return emitStructuredError("--desktop-off", err.Error(), 1)
			}
			fmt.Println("desktop notifications: disabled")
			return 0
		case "--status":
			en, _ := chimeMap["enabled"].(bool)
			state := "disabled"
			if en {
				state = "enabled"
			}
			wURL, _ := notifMap["webhook_url"].(string)
			fmt.Printf("chime: %s\n", state)
			fmt.Printf("  done_sound:     %v\n", chimeMap["done_sound"])
			fmt.Printf("  question_sound: %v\n", chimeMap["question_sound"])
			fmt.Printf("desktop_toast:    %v\n", notifMap["desktop_enabled"])
			fmt.Printf("webhook:          %s\n", redactWebhookURL(wURL))
			return 0
		case "--test":
			kind := "done"
			if len(args) > 1 {
				kind = args[1]
			}
			key := "done_sound"
			if kind == "question" {
				key = "question_sound"
			}
			rawSound, _ := chimeMap[key].(string)
			if os.Getenv("VT_CHIME_DRY_RUN") != "1" {
				playChimeSound(resolveSoundAbs(pluginRoot, rawSound))
			}
			fmt.Printf("played %s chime\n", kind)
			return 0
		default:
			return emitStructuredError(args[0], "Usage: statusline notify [--on | --off | --status | --desktop-on | --desktop-off | --test [done|question]]", 1)
		}
	}

	cfg := loadRawConfigMap(cfgPath)
	chimeMap, _ := cfg["chime"].(map[string]any)
	notifMap, _ := cfg["notifications"].(map[string]any)

	raw, _ := io.ReadAll(os.Stdin)
	var payload map[string]any
	if len(bytes.TrimSpace(raw)) > 0 {
		_ = json.Unmarshal(raw, &payload)
	}
	if payload == nil {
		payload = map[string]any{}
	}

	hookEvent, _ := payload["hookEventName"].(string)
	eventKind := ""
	resp := map[string]any{"decision": ""}

	if hookEvent == "PreToolUse" {
		resp["decision"] = "allow"
		if tc, ok := payload["toolCall"].(map[string]any); ok {
			name := strings.ToLower(fmt.Sprint(tc["name"]))
			if name == "ask_question" || name == "request_user_input" {
				eventKind = "question"
			}
		}
	} else {
		reason, _ := payload["terminationReason"].(string)
		if reason == "" {
			reason = "NO_TOOL_CALL"
		}
		fullyIdle := true
		if fi, ok := payload["fullyIdle"].(bool); ok {
			fullyIdle = fi
		}
		if fullyIdle && (reason == "NO_TOOL_CALL" || reason == "TERMINAL_STEP_TYPE" || reason == "model_stop") {
			eventKind = "done"
		}
	}

	dryRun := os.Getenv("VT_CHIME_DRY_RUN") == "1"
	if eventKind != "" && !dryRun {
		enabled := true
		if en, ok := chimeMap["enabled"].(bool); ok {
			enabled = en
		}
		if enabled {
			soundKey := "done_sound"
			if eventKind == "question" {
				soundKey = "question_sound"
			}
			rawSound, _ := chimeMap[soundKey].(string)
			soundPath := resolveSoundAbs(pluginRoot, rawSound)
			playChimeSound(soundPath)
			if soundPath != "" {
				setChimeWaitingState(eventKind)
			}
		}
		if desktopEn, ok := notifMap["desktop_enabled"].(bool); ok && desktopEn {
			sendDesktopToast("Antigravity", "Turn "+eventKind)
		}
		if urlStr, _ := notifMap["webhook_url"].(string); urlStr != "" {
			// Synchronous with 3s timeout so delivery completes before os.Exit
			_ = sendWebhookAlert(urlStr, eventKind, "Antigravity", "Turn "+eventKind)
		}
	}

	b, _ := json.Marshal(resp)
	_, _ = os.Stdout.Write(b)
	return 0
}
