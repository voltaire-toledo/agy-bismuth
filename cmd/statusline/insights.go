package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type insightsSummary struct {
	Days               int            `json:"days"`
	TranscriptsScanned int            `json:"transcripts_scanned"`
	TotalTurns         int            `json:"total_turns"`
	TotalInputTokens   int64          `json:"total_input_tokens"`
	TotalCachedTokens  int64          `json:"total_cached_tokens"`
	TotalOutputTokens  int64          `json:"total_output_tokens"`
	CacheHitPct        float64        `json:"cache_hit_pct"`
	Models             map[string]int `json:"models"`
}

func scanTranscriptsForInsights(brainDir string, days int) (insightsSummary, error) {
	summary := insightsSummary{
		Days:   days,
		Models: map[string]int{},
	}
	if brainDir == "" {
		home, _ := os.UserHomeDir()
		brainDir = filepath.Join(home, ".gemini", "antigravity-cli", "brain")
	}
	cutoff := time.Now().AddDate(0, 0, -days)
	var scanErr error

	_ = filepath.WalkDir(brainDir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() != "transcript.jsonl" {
			return nil
		}
		info, statErr := d.Info()
		if statErr == nil && info.ModTime().Before(cutoff) {
			return nil
		}
		summary.TranscriptsScanned++
		f, err := os.Open(path)
		if err != nil {
			return nil
		}
		defer f.Close()

		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" {
				continue
			}
			var entry map[string]any
			if json.Unmarshal([]byte(line), &entry) != nil {
				continue
			}
			if entry["type"] == "PLANNER_RESPONSE" {
				summary.TotalTurns++
				if m, ok := entry["model"].(string); ok && m != "" {
					summary.Models[m]++
				}
				usage, _ := entry["usage"].(map[string]any)
				summary.TotalInputTokens += int64(firstNonZeroInt(usage["input_tokens"], entry["input_tokens"]))
				summary.TotalCachedTokens += int64(firstNonZeroInt(usage["cache_read_input_tokens"], usage["cache_read_tokens"], entry["cache_read_input_tokens"], entry["cache_read_tokens"]))
				summary.TotalOutputTokens += int64(firstNonZeroInt(usage["output_tokens"], entry["output_tokens"]))
			}
		}
		if err := sc.Err(); err != nil && scanErr == nil {
			scanErr = fmt.Errorf("error scanning %s: %w", path, err)
		}
		return nil
	})

	denom := summary.TotalInputTokens + summary.TotalCachedTokens
	if denom > 0 {
		summary.CacheHitPct = roundEven1((float64(summary.TotalCachedTokens) / float64(denom)) * 100.0)
	}
	return summary, scanErr
}

func renderInsightsMarkdown(s insightsSummary) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Antigravity Local Insights (Last %d Days)\n\n", s.Days)
	fmt.Fprintf(&b, "| Metric | Value |\n| :--- | :--- |\n")
	fmt.Fprintf(&b, "| Transcripts Scanned | %d |\n", s.TranscriptsScanned)
	fmt.Fprintf(&b, "| Total Planner Turns | %d |\n", s.TotalTurns)
	fmt.Fprintf(&b, "| Uncached Input Tokens | %s |\n", formatTokens(int(s.TotalInputTokens)))
	fmt.Fprintf(&b, "| Cached Input Tokens | %s |\n", formatTokens(int(s.TotalCachedTokens)))
	fmt.Fprintf(&b, "| Output Tokens | %s |\n", formatTokens(int(s.TotalOutputTokens)))
	fmt.Fprintf(&b, "| Overall KV Cache Hit Rate | %.1f%% |\n", s.CacheHitPct)
	return b.String()
}

func renderInsightsHTML(s insightsSummary) string {
	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head><meta charset="utf-8"><title>Antigravity Local Insights</title>
<style>body{background:#0f172a;color:#e2e8f0;font-family:system-ui,sans-serif;padding:2rem}table{border-collapse:collapse;width:100%%;max-width:640px}td,th{border:1px solid #334155;padding:.6rem 1rem;text-align:left}th{background:#1e293b}</style>
</head><body>
<h1>Antigravity Local Insights (Last %d Days)</h1>
<table>
<tr><th>Metric</th><th>Value</th></tr>
<tr><td>Transcripts Scanned</td><td>%d</td></tr>
<tr><td>Total Planner Turns</td><td>%d</td></tr>
<tr><td>Uncached Input Tokens</td><td>%s</td></tr>
<tr><td>Cached Input Tokens</td><td>%s</td></tr>
<tr><td>Output Tokens</td><td>%s</td></tr>
<tr><td>Overall KV Cache Hit Rate</td><td>%.1f%%</td></tr>
</table>
</body></html>
`, s.Days, s.TranscriptsScanned, s.TotalTurns, formatTokens(int(s.TotalInputTokens)), formatTokens(int(s.TotalCachedTokens)), formatTokens(int(s.TotalOutputTokens)), s.CacheHitPct)
}

func runInsights(args []string) int {
	days := 30
	format := "md"
	outPath := ""
	brainDir := ""

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--days":
			if i+1 >= len(args) {
				return emitStructuredError("--days", "Missing integer value for --days", 1)
			}
			v, err := strconv.Atoi(args[i+1])
			if err != nil || v <= 0 {
				return emitStructuredError("--days", "Invalid --days value", 1)
			}
			days = v
			i++
		case "--format":
			if i+1 >= len(args) {
				return emitStructuredError("--format", "Missing value for --format (md|html|json)", 1)
			}
			format = strings.ToLower(args[i+1])
			i++
		case "--out":
			if i+1 >= len(args) {
				return emitStructuredError("--out", "Missing file path for --out", 1)
			}
			outPath = args[i+1]
			i++
		case "--brain-dir":
			if i+1 >= len(args) {
				return emitStructuredError("--brain-dir", "Missing directory path for --brain-dir", 1)
			}
			brainDir = args[i+1]
			i++
		default:
			return emitStructuredError(args[i], "Usage: statusline insights [--days N] [--format md|html|json] [--out FILE] [--brain-dir DIR]", 1)
		}
	}

	summary, scanErr := scanTranscriptsForInsights(brainDir, days)
	if scanErr != nil {
		return emitStructuredError("insights", scanErr.Error(), 1)
	}
	var content string
	switch format {
	case "json":
		b, _ := json.MarshalIndent(summary, "", "  ")
		content = string(b) + "\n"
	case "html":
		content = renderInsightsHTML(summary)
	case "md", "markdown":
		content = renderInsightsMarkdown(summary)
	default:
		return emitStructuredError("--format", fmt.Sprintf("Unsupported format %q (expected md, html, or json)", format), 1)
	}

	if outPath != "" {
		if err := os.WriteFile(outPath, []byte(content), 0o644); err != nil {
			return emitStructuredError("--out", err.Error(), 1)
		}
		fmt.Printf("Wrote insights report to %s\n", outPath)
		return 0
	}
	fmt.Print(content)
	return 0
}
