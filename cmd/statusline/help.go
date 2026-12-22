package main

import (
	"fmt"
	"io"
)

func printUsage(w io.Writer) {
	fmt.Fprintf(w, `agy-bismuth statusline (%s)

Usage:
  statusline [flags]
  statusline <subcommand> [args...]

When invoked with no arguments, reads an Antigravity CLI statusline JSON
payload from stdin and writes an ANSI truecolor statusline to stdout.

Subcommands:
  statusline                   Render statusline from stdin JSON (default)
  rtk-rewrite                  PreToolUse RTK command auto-rewriter (--on|--off|--status|--test <cmd>)
  post-edit                    PostToolUse auto-formatter & validator (--on|--off|--status|--check <file>)
  context-guard                PreInvocation KV cache TTL & spend guardrails (--on|--off|--status|--detect-ttl)
  notify                       Stop/PreToolUse chimes, toasts & webhooks (--on|--off|--status|--test)
  insights                     Local transcript & Lean 3 M's analytics (--days N --format md|html|json --out FILE)
  configure-chime              Interactive chime & notification configurator
  health                       Run full plugin installation & hook health check

Flags:
  -h, --help                   Show this help message and exit
  -v, --version                Print version information and exit
      --gen-config [path]      Generate a boilerplate configuration.json (default: configuration.json)
      --force                  Overwrite existing file when used with --gen-config

Examples:
  echo '{"workspace":{"current_dir":"."},"model":{"display_name":"Gemini 4 Neon (Low)"}}' | statusline
  statusline --gen-config
  statusline rtk-rewrite --test "git status"
  statusline insights --days 7 --format md
  statusline health
`, version)
}
