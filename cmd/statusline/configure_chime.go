package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

func runConfigureChime(args []string) int {
	_, _, cfgPath := resolvePluginPaths()
	cfg := loadRawConfigMap(cfgPath)

	chimeMap, ok := cfg["chime"].(map[string]any)
	if !ok {
		chimeMap = map[string]any{
			"enabled":            true,
			"done_sound":         "assets/sounds/chime.wav",
			"question_sound":     "assets/sounds/quick-ping.wav",
			"show_in_statusline": true,
			"position":           "first",
		}
		cfg["chime"] = chimeMap
	}

	if len(args) > 0 && (args[0] == "--status" || args[0] == "-s") {
		fmt.Printf("Chime enabled:        %v\n", chimeMap["enabled"])
		fmt.Printf("Show in statusline:   %v (position: %v)\n", chimeMap["show_in_statusline"], chimeMap["position"])
		fmt.Printf("Done sound:           %v\n", chimeMap["done_sound"])
		fmt.Printf("Question sound:       %v\n", chimeMap["question_sound"])
		return 0
	}

	fmt.Println("=== VT Antigravity Chime Configurator ===")
	fmt.Printf("Current: enabled=%v, show_in_statusline=%v, position=%v\n", chimeMap["enabled"], chimeMap["show_in_statusline"], chimeMap["position"])
	fmt.Print("Toggle chime enabled? [y/n/Enter to keep]: ")
	sc := bufio.NewScanner(os.Stdin)
	if sc.Scan() {
		ans := strings.TrimSpace(strings.ToLower(sc.Text()))
		if ans == "y" || ans == "yes" {
			chimeMap["enabled"] = true
		} else if ans == "n" || ans == "no" {
			chimeMap["enabled"] = false
		}
	}
	if err := saveRawConfigMap(cfgPath, cfg); err != nil {
		return emitStructuredError("configure-chime", err.Error(), 1)
	}
	fmt.Printf("Saved chime settings to %s\n", cfgPath)
	return 0
}
