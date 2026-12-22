package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

func runHealthCheck(args []string) int {
	_, pluginRoot, cfgPath := resolvePluginPaths()
	fmt.Println("=== agy-bismuth Health Check (Go) ===")
	fmt.Printf(" Platform: %s %s\n", runtime.GOOS, runtime.GOARCH)

	passed := 0
	failed := 0
	check := func(name string, ok bool, detail string) {
		if ok {
			passed++
			fmt.Printf("  [PASS] %-30s %s\n", name, detail)
		} else {
			failed++
			fmt.Printf("  [FAIL] %-30s %s\n", name, detail)
		}
	}

	// 1. Plugin root & manifest
	manifestPath := filepath.Join(pluginRoot, "plugin.json")
	if raw, err := os.ReadFile(manifestPath); err == nil {
		var m map[string]any
		if json.Unmarshal(raw, &m) == nil {
			check("Manifest (plugin.json)", true, fmt.Sprintf("%v v%v", m["displayName"], m["version"]))
		} else {
			check("Manifest (plugin.json)", false, "invalid JSON")
		}
	} else {
		check("Manifest (plugin.json)", false, err.Error())
	}

	// 2. hooks.json
	hooksPath := filepath.Join(pluginRoot, "hooks.json")
	if raw, err := os.ReadFile(hooksPath); err == nil {
		var h map[string]any
		check("Hooks (hooks.json)", json.Unmarshal(raw, &h) == nil, hooksPath)
	} else {
		check("Hooks (hooks.json)", false, err.Error())
	}

	// 3. config.json
	if raw, err := os.ReadFile(cfgPath); err == nil {
		var c map[string]any
		check("Config (config.json)", json.Unmarshal(raw, &c) == nil, cfgPath)
	} else {
		check("Config (config.json)", false, err.Error())
	}

	// 4. Statusline render smoke & latency
	t0 := time.Now()
	cfg := loadConfig()
	sample := `{"workspace":{"current_dir":"."},"model":{"display_name":"Gemini 4 Neon (Low)"},"context_window":{"total_input_tokens":110000,"context_window_size":1048576,"used_percentage":21.484375},"terminal_width":140}`
	out, _ := renderStatusline(sample, cfg)
	elapsed := time.Since(t0)
	check("Statusline Render", out != "", fmt.Sprintf("rendered in %v", elapsed.Round(time.Microsecond)))

	fmt.Printf(" Summary: %d passed, %d failed\n", passed, failed)
	if failed > 0 {
		return 1
	}
	return 0
}
