package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func resolvePluginPaths() (scriptDir, pluginRoot, configPath string) {
	exe, err := os.Executable()
	if err == nil {
		scriptDir = filepath.Dir(exe)
		if _, err := os.Stat(filepath.Join(scriptDir, "config.json")); err == nil {
			pluginRoot = filepath.Clean(filepath.Join(scriptDir, ".."))
			configPath = filepath.Join(scriptDir, "config.json")
			return
		}
	}
	if envRoot := os.Getenv("PLUGIN_ROOT"); envRoot != "" {
		pluginRoot = filepath.Clean(envRoot)
		scriptDir = filepath.Join(pluginRoot, "scripts")
		configPath = filepath.Join(scriptDir, "config.json")
		return
	}
	home, _ := os.UserHomeDir()
	pluginRoot = filepath.Join(home, ".gemini", "config", "plugins", "agy-bismuth")
	scriptDir = filepath.Join(pluginRoot, "scripts")
	configPath = filepath.Join(scriptDir, "config.json")
	return
}

func main() {
	args := os.Args[1:]

	if len(args) > 0 {
		switch args[0] {
		case "statusline":
			runStatusline()
			return
		case "rtk-rewrite":
			os.Exit(runRTKRewrite(args[1:]))
		case "post-edit":
			os.Exit(runPostEditCheck(args[1:]))
		case "context-guard":
			os.Exit(runContextGuard(args[1:]))
		case "notify":
			os.Exit(runNotifyDone(args[1:]))
		case "insights":
			os.Exit(runInsights(args[1:]))
		case "configure-chime":
			os.Exit(runConfigureChime(args[1:]))
		case "health":
			os.Exit(runHealthCheck(args[1:]))
		}
	}

	genConfig := false
	genConfigPath := ""
	force := false

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-v", "--version":
			fmt.Printf("agy-bismuth statusline %s\n", version)
			return
		case "-h", "--help":
			printUsage(os.Stdout)
			return
		case "--force":
			force = true
		case "--gen-config":
			genConfig = true
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				genConfigPath = args[i+1]
				i++
			}
		default:
			if strings.HasPrefix(args[i], "-") || args[i] != "" {
				fmt.Fprintf(os.Stderr, "Error: unknown command or flag %q (run --help for usage)\n", args[i])
				os.Exit(2)
			}
		}
	}

	if genConfig {
		if err := generateBoilerplateConfig(genConfigPath, force); err != nil {
			fmt.Fprintln(os.Stderr, "Error:", err)
			os.Exit(1)
		}
		return
	}

	runStatusline()
}
