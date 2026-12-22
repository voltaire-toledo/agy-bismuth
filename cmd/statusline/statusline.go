package main

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type RGB [3]int

type Config struct {
	Cache struct {
		Dial100   string   `json:"dial_100"`
		Dial75    string   `json:"dial_75"`
		Dial50    string   `json:"dial_50"`
		Dial25    string   `json:"dial_25"`
		Dial0     string   `json:"dial_0"`
		IconFire  string   `json:"icon_fire"`
		IconSun   string   `json:"icon_sun"`
		IconHalf  string   `json:"icon_half"`
		IconLow   string   `json:"icon_low"`
		IconSnow  string   `json:"icon_snow"`
		ColorCold [2][]int `json:"color_cold"`
		ColorHigh [2][]int `json:"color_high"`
		ColorMed  [2][]int `json:"color_med"`
		ColorLow  [2][]int `json:"color_low"`
	} `json:"cache"`
	Context struct {
		PillCapLeft     string   `json:"pill_cap_left"`
		PillCapRight    string   `json:"pill_cap_right"`
		ColorUnfilledBg []int    `json:"color_unfilled_bg"`
		ColorUnfilledFg []int    `json:"color_unfilled_fg"`
		Icon100         string   `json:"icon_100"`
		Icon75          string   `json:"icon_75"`
		Icon50          string   `json:"icon_50"`
		Icon25          string   `json:"icon_25"`
		Icon0           string   `json:"icon_0"`
		ColorHigh       [2][]int `json:"color_high"`
		ColorMed        [2][]int `json:"color_med"`
		ColorLow        [2][]int `json:"color_low"`
		ColorSafe       [2][]int `json:"color_safe"`
	} `json:"context"`
	Model struct {
		Icon             string `json:"icon"`
		ClaudeIcon       string `json:"claude_icon"`
		EffortLowIcon    string `json:"effort_low_icon"`
		EffortMedIcon    string `json:"effort_med_icon"`
		EffortHighIcon   string `json:"effort_high_icon"`
		EffortXHighIcon  string `json:"effort_xhigh_icon"`
		ColorStart       []int  `json:"color_start"`
		ColorEnd         []int  `json:"color_end"`
		ClaudeColorStart []int  `json:"claude_color_start"`
		ClaudeColorEnd   []int  `json:"claude_color_end"`
	} `json:"model"`
	Separator struct {
		Icon  string `json:"icon"`
		Color []int  `json:"color"`
	} `json:"separator"`
	Quota5h struct {
		Icon       string `json:"icon"`
		ColorStart []int  `json:"color_start"`
		ColorEnd   []int  `json:"color_end"`
	} `json:"quota_5h"`
	QuotaWeekly struct {
		Icon       string `json:"icon"`
		ColorStart []int  `json:"color_start"`
		ColorEnd   []int  `json:"color_end"`
	} `json:"quota_weekly"`
	Cost struct {
		Icon       string `json:"icon"`
		ColorStart []int  `json:"color_start"`
		ColorEnd   []int  `json:"color_end"`
	} `json:"cost"`
	Workspace struct {
		FolderIcon string `json:"folder_icon"`
		BranchIcon string `json:"branch_icon"`
		ColorStart []int  `json:"color_start"`
		ColorEnd   []int  `json:"color_end"`
	} `json:"workspace"`
	Permissions map[string]struct {
		Icon        string `json:"icon"`
		Label       string `json:"label"`
		LabelNarrow string `json:"label_narrow"`
		ColorStart  []int  `json:"color_start"`
		ColorEnd    []int  `json:"color_end"`
	} `json:"permissions"`
	Chime struct {
		Enabled          *bool  `json:"enabled"`
		ShowInStatusline bool   `json:"show_in_statusline"`
		Position         string `json:"position"`
		IconEnabled      string `json:"icon_enabled"`
		IconDisabled     string `json:"icon_disabled"`
		IconWaiting      string `json:"icon_waiting"`
		ColorEnabled     []int  `json:"color_enabled"`
		ColorDisabled    []int  `json:"color_disabled"`
		ColorWaiting     []int  `json:"color_waiting"`
	} `json:"chime"`
}

var (
	version = "0.1.0-dev"

	reEffortTag    = regexp.MustCompile(`(?i)\(Low\)|\(Medium\)|\(High\)|\(XHigh\)|\(Max\)`)
	reVendorPrefix = regexp.MustCompile(`(?i)^(Gemini|Claude)\s+`)
	reClaude       = regexp.MustCompile(`(?i)opus|sonnet|claude`)
	reLeadingNum   = regexp.MustCompile(`^[0-9.]+\s*`)
)

func loadConfig() Config {
	var cfg Config
	candidates := []string{}
	if exe, err := os.Executable(); err == nil {
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			candidates = append(candidates, filepath.Join(filepath.Dir(resolved), "config.json"))
		}
		candidates = append(candidates, filepath.Join(filepath.Dir(exe), "config.json"))
	}
	candidates = append(candidates,
		filepath.Join("scripts", "config.json"),
		"config.json",
		filepath.Join("..", "..", "scripts", "config.json"),
	)
	for _, p := range candidates {
		if data, err := os.ReadFile(p); err == nil {
			if json.Unmarshal(data, &cfg) == nil {
				return cfg
			}
		}
	}
	return cfg
}

func rgbOrDefault(slice []int, def RGB) RGB {
	if len(slice) >= 3 {
		return RGB{slice[0], slice[1], slice[2]}
	}
	return def
}

func pairOrDefault(pair [2][]int, def1, def2 RGB) (RGB, RGB) {
	return rgbOrDefault(pair[0], def1), rgbOrDefault(pair[1], def2)
}

func strOrDefault(s, def string) string {
	if s != "" {
		return s
	}
	return def
}

// roundEven1 matches Python's round(val, 1) round-half-to-even behavior
func roundEven1(val float64) float64 {
	return math.RoundToEven(val*10.0) / 10.0
}

// roundEven0 matches Python's f"{val:.0f}" round-half-to-even formatting
func formatRound0(val float64) string {
	r := math.RoundToEven(val)
	if r == 0 {
		r = 0 // avoid -0
	}
	return fmt.Sprintf("%.0f", r)
}

// formatFloat1Py matches Python's str(round(val, 1)) where 1.0 -> "1.0" and 1.3 -> "1.3"
func formatPyFloat1(val float64) string {
	return fmt.Sprintf("%.1f", roundEven1(val))
}

func formatTokens(count int) string {
	if count >= 1_000_000 {
		return fmt.Sprintf("%.2fM", float64(count)/1_000_000.0)
	} else if count >= 1_000 {
		return fmt.Sprintf("%sk", formatRound0(float64(count)/1_000.0))
	}
	return strconv.Itoa(count)
}

func formatContextLimit(count int) string {
	if count >= 1_000_000 {
		m := float64(count) / 1_000_000.0
		rounded := math.Round(m)
		if math.Abs(m-rounded) < 0.05 {
			return fmt.Sprintf("%.0fM", rounded)
		}
		return fmt.Sprintf("%.1fM", m)
	} else if count >= 1_000 {
		if count%1024 == 0 && count%1000 != 0 {
			return fmt.Sprintf("%dk", count/1024)
		}
		return fmt.Sprintf("%dk", int(math.Round(float64(count)/1000.0)))
	}
	return strconv.Itoa(count)
}

func formatDuration(secVal any, isoStr string, isWeekly bool) string {
	var hasSec bool
	var seconds float64

	switch v := secVal.(type) {
	case float64:
		seconds = v
		hasSec = true
	case int:
		seconds = float64(v)
		hasSec = true
	case int64:
		seconds = float64(v)
		hasSec = true
	}

	if !hasSec && isoStr != "" {
		norm := strings.Replace(isoStr, "Z", "+00:00", 1)
		if dt, err := time.Parse(time.RFC3339, norm); err == nil {
			seconds = time.Until(dt).Seconds()
			hasSec = true
		} else if dt, err := time.Parse(time.RFC3339Nano, norm); err == nil {
			seconds = time.Until(dt).Seconds()
			hasSec = true
		}
	}
	if !hasSec {
		return ""
	}
	secInt := int(seconds)
	if secInt < 0 {
		secInt = 0
	}
	days := secInt / 86400
	hours := (secInt % 86400) / 3600
	mins := (secInt % 3600) / 60

	if isWeekly {
		if days > 0 {
			return fmt.Sprintf("%dd", days)
		} else if hours > 0 {
			return fmt.Sprintf("%dh", hours)
		}
		return fmt.Sprintf("%dm", mins)
	}
	if hours > 0 {
		return fmt.Sprintf("%dh%02dm", hours, mins)
	}
	return fmt.Sprintf("%dm", mins)
}

func getGitBranch(cwd string) string {
	if cwd == "" {
		return ""
	}
	cur, err := filepath.Abs(cwd)
	if err != nil {
		return ""
	}
	for cur != "" {
		gitPath := filepath.Join(cur, ".git")
		if info, err := os.Stat(gitPath); err == nil {
			if !info.IsDir() {
				if data, err := os.ReadFile(gitPath); err == nil {
					line := strings.TrimSpace(strings.SplitN(string(data), "\n", 2)[0])
					if strings.HasPrefix(line, "gitdir:") {
						rel := strings.TrimSpace(line[7:])
						if filepath.IsAbs(rel) {
							gitPath = filepath.Clean(rel)
						} else {
							gitPath = filepath.Clean(filepath.Join(cur, rel))
						}
					}
				}
			}
			headFile := filepath.Join(gitPath, "HEAD")
			if data, err := os.ReadFile(headFile); err == nil {
				head := strings.TrimSpace(strings.SplitN(string(data), "\n", 2)[0])
				if strings.HasPrefix(head, "ref: refs/heads/") {
					return head[16:]
				}
				if len(head) > 7 {
					return head[:7]
				}
				return head
			}
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	return ""
}

func renderContextPill(cfg Config, pct float64, c1, c2 RGB) string {
	pctVal := int(math.RoundToEven(pct))
	pctStr := fmt.Sprintf("%d%%", pctVal)
	if pctVal > 999 {
		pctStr = "999%"
	}
	barLen := 7
	padTotal := barLen - len(pctStr)
	if padTotal < 0 {
		padTotal = 0
	}
	padLeft := padTotal / 2
	padRight := padTotal - padLeft
	label := strings.Repeat(" ", padLeft) + pctStr + strings.Repeat(" ", padRight)
	if len(label) > barLen {
		label = label[:barLen]
	}

	fillCount := int(math.Round((pct / 100.0) * float64(barLen)))
	if pct > 0 && fillCount == 0 {
		fillCount = 1
	}
	if fillCount > barLen {
		fillCount = barLen
	}

	unfilledBg := rgbOrDefault(cfg.Context.ColorUnfilledBg, RGB{55, 65, 81})
	unfilledFg := rgbOrDefault(cfg.Context.ColorUnfilledFg, RGB{241, 245, 249})
	capLeft := strOrDefault(cfg.Context.PillCapLeft, "\ue0b6")
	capRight := strOrDefault(cfg.Context.PillCapRight, "\ue0b4")

	leftBg := unfilledBg
	if fillCount > 0 {
		leftBg = c1
	}
	rightBg := unfilledBg
	if fillCount >= barLen {
		rightBg = c2
	}

	cReset := "\033[0m"
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("\033[38;2;%d;%d;%dm%s%s", leftBg[0], leftBg[1], leftBg[2], capLeft, cReset))

	for i, ch := range label {
		if i < fillCount {
			t := 0.0
			if barLen > 1 {
				t = float64(i) / float64(barLen-1)
			}
			bgR := int(float64(c1[0]) + float64(c2[0]-c1[0])*t)
			bgG := int(float64(c1[1]) + float64(c2[1]-c1[1])*t)
			bgB := int(float64(c1[2]) + float64(c2[2]-c1[2])*t)
			sb.WriteString(fmt.Sprintf("\033[48;2;%d;%d;%dm\033[38;2;15;23;42m\033[1m%c%s", bgR, bgG, bgB, ch, cReset))
		} else {
			sb.WriteString(fmt.Sprintf("\033[48;2;%d;%d;%dm\033[38;2;%d;%d;%dm%c%s",
				unfilledBg[0], unfilledBg[1], unfilledBg[2],
				unfilledFg[0], unfilledFg[1], unfilledFg[2],
				ch, cReset))
		}
	}

	sb.WriteString(fmt.Sprintf("\033[38;2;%d;%d;%dm%s%s", rightBg[0], rightBg[1], rightBg[2], capRight, cReset))
	return sb.String()
}

func getContextGauge(cfg Config, pct float64) string {
	if pct >= 87.5 {
		return strOrDefault(cfg.Context.Icon100, "\uf240")
	}
	if pct >= 62.5 {
		return strOrDefault(cfg.Context.Icon75, "\uf241")
	}
	if pct >= 37.5 {
		return strOrDefault(cfg.Context.Icon50, "\uf242")
	}
	if pct >= 12.5 {
		return strOrDefault(cfg.Context.Icon25, "\uf243")
	}
	return strOrDefault(cfg.Context.Icon0, "\uf244")
}

func getCacheHeat(cfg Config, rate float64, cached int) string {
	if cached == 0 {
		return strOrDefault(cfg.Cache.IconSnow, "\uf2dc")
	}
	if rate >= 87.5 {
		return strOrDefault(cfg.Cache.IconFire, "\uf06d")
	}
	if rate >= 62.5 {
		return strOrDefault(cfg.Cache.IconSun, "\uf185")
	}
	if rate >= 37.5 {
		return strOrDefault(cfg.Cache.IconHalf, "\uf2c9")
	}
	return strOrDefault(cfg.Cache.IconLow, "\uf2cb")
}

func letterGradient(text string, fromRGB, toRGB RGB) string {
	runes := []rune(text)
	length := len(runes)
	if length <= 1 {
		return fmt.Sprintf("\033[38;2;%d;%d;%dm%s\033[0m", fromRGB[0], fromRGB[1], fromRGB[2], text)
	}
	var b strings.Builder
	r1, g1, b1 := float64(fromRGB[0]), float64(fromRGB[1]), float64(fromRGB[2])
	r2, g2, b2 := float64(toRGB[0]), float64(toRGB[1]), float64(toRGB[2])
	denom := float64(length - 1)
	for i, ch := range runes {
		t := float64(i) / denom
		r := int(r1 + t*(r2-r1))
		g := int(g1 + t*(g2-g1))
		bl := int(b1 + t*(b2-b1))
		fmt.Fprintf(&b, "\033[38;2;%d;%d;%dm%c", r, g, bl, ch)
	}
	b.WriteString("\033[0m")
	return b.String()
}

func checkDangerouslySkipPermissions() bool {
	if os.Getenv("AGY_DANGEROUSLY_SKIP_PERMISSIONS") == "1" ||
		os.Getenv("ANTIGRAVITY_DANGEROUSLY_SKIP_PERMISSIONS") == "1" {
		return true
	}
	return checkDangerouslySkipPermissionsOS()
}

func getPermissionInfo(cfg Config, data map[string]any) (string, string, string, RGB, RGB) {
	rawPerm := ""

	if s, ok := data["tool_permission"].(string); ok && s != "" {
		rawPerm = strings.ToLower(s)
	} else if s, ok := data["toolPermission"].(string); ok && s != "" {
		rawPerm = strings.ToLower(s)
	} else if s, ok := data["permission"].(string); ok && s != "" {
		rawPerm = strings.ToLower(s)
	} else if m, ok := data["mode"].(string); ok {
		if m == "plan" || m == "strict" {
			rawPerm = "strict"
		} else if m == "accept-edits" {
			rawPerm = "always-proceed"
		}
	}

	if rawPerm == "" && checkDangerouslySkipPermissions() {
		rawPerm = "always-proceed"
	}

	if rawPerm == "" {
		if sb, ok := data["sandbox"].(map[string]any); ok {
			if enabled, ok := sb["enabled"].(bool); ok && enabled {
				rawPerm = "proceed-in-sandbox"
			}
		}
	}

	if rawPerm == "" {
		if home, err := os.UserHomeDir(); err == nil {
			settingsPath := filepath.Join(home, ".gemini", "antigravity-cli", "settings.json")
			if raw, err := os.ReadFile(settingsPath); err == nil {
				var st map[string]any
				if json.Unmarshal(raw, &st) == nil {
					if tp, ok := st["toolPermission"].(string); ok {
						rawPerm = strings.ToLower(tp)
					}
				}
			}
		}
	}

	var key, defIcon, defLabel string
	var defC1, defC2 RGB

	switch rawPerm {
	case "proceed-in-sandbox", "sandbox":
		key = "sandbox"
		defIcon = "\U000f07fe"
		defLabel = "Sandbox"
		defC1, defC2 = RGB{52, 211, 153}, RGB{110, 231, 183}
	case "always-proceed", "accept-edits", "auto":
		key = "auto"
		defIcon = "\U000f140b"
		defLabel = "Auto"
		defC1, defC2 = RGB{245, 158, 11}, RGB{251, 191, 36}
	case "strict", "plan":
		key = "strict"
		defIcon = "\uf023"
		defLabel = "Strict"
		defC1, defC2 = RGB{244, 63, 94}, RGB{225, 29, 72}
	default:
		key = "review"
		defIcon = "\ueb33"
		defLabel = "Review"
		defC1, defC2 = RGB{96, 165, 250}, RGB{147, 197, 253}
	}

	item := cfg.Permissions[key]
	icon := strOrDefault(item.Icon, defIcon)
	label := strOrDefault(item.Label, defLabel)
	labelNarrow := strOrDefault(item.LabelNarrow, label)
	c1 := rgbOrDefault(item.ColorStart, defC1)
	c2 := rgbOrDefault(item.ColorEnd, defC2)

	return icon, label, labelNarrow, c1, c2
}

func asInt(v any) (int, bool) {
	switch val := v.(type) {
	case float64:
		return int(val), true
	case int:
		return val, true
	case int64:
		return int(val), true
	}
	return 0, false
}

func firstNonZeroInt(vals ...any) int {
	for _, v := range vals {
		if i, ok := asInt(v); ok && i != 0 {
			return i
		}
	}
	return 0
}

// baseNameCrossPlatform extracts the base directory name even if a Windows path (e.g. "D:/CODE/VT-Antigravity-Plugin") is passed on Unix.
func baseNameCrossPlatform(p string) string {
	if p == "" {
		return ""
	}
	norm := strings.ReplaceAll(p, "\\", "/")
	norm = strings.TrimRight(norm, "/")
	if norm == "" {
		return ""
	}
	if idx := strings.LastIndex(norm, "/"); idx != -1 {
		return norm[idx+1:]
	}
	return filepath.Base(p)
}

func renderStatusline(raw string, cfg Config) (string, string) {
	if strings.TrimSpace(raw) == "" {
		return "", ""
	}
	var data map[string]any
	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		return "", ""
	}

	// 1. Model & Reasoning Effort
	modelObj := data["model"]
	if modelObj == nil {
		modelObj = data["model_name"]
	}
	modelName := "Gemini"
	effort := ""

	if mMap, ok := modelObj.(map[string]any); ok {
		if dn, ok := mMap["display_name"].(string); ok && dn != "" {
			modelName = dn
		} else if id, ok := mMap["id"].(string); ok && id != "" {
			modelName = id
		}
		if ef, ok := mMap["effort"].(string); ok {
			effort = strings.ToLower(ef)
		}
	} else if dn, ok := data["display_name"].(string); ok && dn != "" {
		modelName = dn
		if ef, ok := data["effort"].(string); ok {
			effort = strings.ToLower(ef)
		}
	} else if s, ok := modelObj.(string); ok && s != "" {
		modelName = s
	}

	cleanModel := strings.TrimSpace(reEffortTag.ReplaceAllString(modelName, ""))
	shortModel := strings.TrimSpace(reVendorPrefix.ReplaceAllString(cleanModel, ""))
	isClaude := reClaude.MatchString(modelName)

	effortIcon := ""
	if strings.Contains(effort, "xhigh") || strings.Contains(effort, "max") {
		effortIcon = " " + strOrDefault(cfg.Model.EffortXHighIcon, "\U000f0928")
	} else if strings.Contains(effort, "high") {
		effortIcon = " " + strOrDefault(cfg.Model.EffortHighIcon, "\U000f0925")
	} else if strings.Contains(effort, "med") {
		effortIcon = " " + strOrDefault(cfg.Model.EffortMedIcon, "\U000f0922")
	} else if strings.Contains(effort, "low") {
		effortIcon = " " + strOrDefault(cfg.Model.EffortLowIcon, "\U000f091f")
	}

	// 2. Token Counts
	cw, _ := data["context_window"].(map[string]any)
	cur, _ := cw["current_usage"].(map[string]any)

	uncachedIn := firstNonZeroInt(cur["input_tokens"], data["input_tokens"])
	cachedIn := firstNonZeroInt(cur["cache_read_input_tokens"], cur["cache_read_tokens"], data["cache_read_tokens"], data["cache_read_input_tokens"])
	outTokens := firstNonZeroInt(cur["output_tokens"], data["output_tokens"])

	totalIn := firstNonZeroInt(cw["total_input_tokens"])
	if totalIn == 0 {
		totalIn = uncachedIn + cachedIn
	}
	maxContext := firstNonZeroInt(cw["context_window_size"])
	if maxContext == 0 {
		maxContext = 1_048_576
	}

	var contextPct float64
	if up, ok := cw["used_percentage"].(float64); ok {
		contextPct = roundEven1(up)
		if up > 0 && totalIn > 0 && maxContext > 0 {
			inferred := int(math.Round(float64(totalIn) / (up / 100.0)))
			if inferred > 0 && math.Abs(float64(inferred-maxContext))/float64(maxContext) > 0.10 {
				maxContext = inferred
			}
		}
	} else if maxContext > 0 {
		contextPct = roundEven1((float64(totalIn) / float64(maxContext)) * 100.0)
	}

	// 3. Cache Metrics
	currentTurnIn := uncachedIn + cachedIn
	var hitRate float64
	if currentTurnIn > 0 {
		hitRate = roundEven1((float64(cachedIn) / float64(currentTurnIn)) * 100.0)
	}

	costUncached := float64(uncachedIn) * 0.00000015
	costCached := float64(cachedIn) * 0.0000000375
	costOut := float64(outTokens) * 0.0000006
	turnCostEst := costUncached + costCached + costOut
	turnTokensSpent := uncachedIn + outTokens

	fmtContextIn := formatTokens(totalIn)
	fmtCached := formatTokens(cachedIn)
	fmtSpent := formatTokens(turnTokensSpent)

	// 4. Quota Extraction
	quota, _ := data["quota"].(map[string]any)
	var g5h, gwk map[string]any
	if isClaude {
		g5h, _ = quota["3p-5h"].(map[string]any)
		gwk, _ = quota["3p-weekly"].(map[string]any)
	}
	if len(g5h) == 0 {
		if m, ok := quota["gemini-5h"].(map[string]any); ok && len(m) > 0 {
			g5h = m
		} else {
			g5h, _ = quota["3p-5h"].(map[string]any)
		}
	}
	if len(gwk) == 0 {
		if m, ok := quota["gemini-weekly"].(map[string]any); ok && len(m) > 0 {
			gwk = m
		} else {
			gwk, _ = quota["3p-weekly"].(map[string]any)
		}
	}

	var hasFrac5h, hasFracWk bool
	var frac5h, fracWk float64
	var time5h, timeWk string

	if g5h != nil {
		if rf, ok := g5h["remaining_fraction"].(float64); ok {
			frac5h = roundEven1(rf * 100.0)
			hasFrac5h = true
		}
		rt, _ := g5h["reset_time"].(string)
		time5h = formatDuration(g5h["reset_in_seconds"], rt, false)
	}
	if gwk != nil {
		if rf, ok := gwk["remaining_fraction"].(float64); ok {
			fracWk = roundEven1(rf * 100.0)
			hasFracWk = true
		}
		rt, _ := gwk["reset_time"].(string)
		timeWk = formatDuration(gwk["reset_in_seconds"], rt, true)
	}

	nfModel := strOrDefault(cfg.Model.Icon, "\uf51b")
	if isClaude {
		nfModel = strOrDefault(cfg.Model.ClaudeIcon, "\uec82")
	}
	plSep := strOrDefault(cfg.Separator.Icon, "\ue0b1")
	nfCoin := strOrDefault(cfg.Cost.Icon, "\U000f0820")
	nfCal := strOrDefault(cfg.QuotaWeekly.Icon, "\uf073")
	nfClock := strOrDefault(cfg.Quota5h.Icon, "\uf017")

	_ = getContextGauge(cfg, contextPct)
	iconCacheHeat := getCacheHeat(cfg, hitRate, cachedIn)

	cReset := "\033[0m"
	sepCol := rgbOrDefault(cfg.Separator.Color, RGB{100, 116, 139})
	cDim := fmt.Sprintf("\033[38;2;%d;%d;%dm", sepCol[0], sepCol[1], sepCol[2])

	termWidth := firstNonZeroInt(data["terminal_width"])
	if termWidth == 0 {
		if cols, err := strconv.Atoi(os.Getenv("COLUMNS")); err == nil && cols > 0 {
			termWidth = cols
		} else {
			termWidth = 120
		}
	}
	isNarrow := termWidth < 85
	isMedium := termWidth < 115

	var segments []string

	// Segment 0: Workspace
	wsDir := ""
	switch ws := data["workspace"].(type) {
	case string:
		wsDir = ws
	case map[string]any:
		if cd, ok := ws["current_dir"].(string); ok && cd != "" {
			wsDir = cd
		} else if pd, ok := ws["project_dir"].(string); ok && pd != "" {
			wsDir = pd
		}
	}
	cwd, _ := data["cwd"].(string)
	if cwd == "" {
		cwd = wsDir
	}
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	baseDir := baseNameCrossPlatform(cwd)
	branch := ""
	if vcs, ok := data["vcs"].(map[string]any); ok {
		branch, _ = vcs["branch"].(string)
	}
	if branch == "" {
		branch = getGitBranch(cwd)
	}

	if baseDir != "" {
		folderIcon := strOrDefault(cfg.Workspace.FolderIcon, "\uf07c")
		branchIcon := strOrDefault(cfg.Workspace.BranchIcon, "\uf418")
		wsC1 := rgbOrDefault(cfg.Workspace.ColorStart, RGB{147, 197, 253})
		wsC2 := rgbOrDefault(cfg.Workspace.ColorEnd, RGB{96, 165, 250})

		wsText := baseDir
		if branch != "" {
			if isNarrow {
				wsText = fmt.Sprintf("%s:%s", baseDir, branch)
			} else {
				wsText = fmt.Sprintf("%s %s %s", baseDir, branchIcon, branch)
			}
		}
		gradWs := letterGradient(wsText, wsC1, wsC2)
		segments = append(segments, fmt.Sprintf("\033[38;2;%d;%d;%dm%s %s", wsC1[0], wsC1[1], wsC1[2], folderIcon, gradWs))
	}

	// Segment: Permissions
	permIcon, permLabel, permNarrow, permC1, permC2 := getPermissionInfo(cfg, data)
	permText := permLabel
	if isNarrow {
		permText = permNarrow
	}
	gradPerm := letterGradient(permText, permC1, permC2)
	segments = append(segments, fmt.Sprintf("\033[38;2;%d;%d;%dm%s %s", permC1[0], permC1[1], permC1[2], permIcon, gradPerm))

	// Segment 1: Model
	modelDisplay := shortModel
	if isMedium {
		stripped := strings.TrimSpace(reLeadingNum.ReplaceAllString(shortModel, ""))
		if stripped != "" {
			modelDisplay = stripped
		}
	}
	modelStr := modelDisplay + effortIcon
	var modC1, modC2 RGB
	if isClaude {
		modC1 = rgbOrDefault(cfg.Model.ClaudeColorStart, RGB{217, 119, 6})
		modC2 = rgbOrDefault(cfg.Model.ClaudeColorEnd, RGB{249, 115, 22})
	} else {
		modC1 = rgbOrDefault(cfg.Model.ColorStart, RGB{0, 210, 255})
		modC2 = rgbOrDefault(cfg.Model.ColorEnd, RGB{168, 85, 247})
	}
	gradModel := letterGradient(modelStr, modC1, modC2)
	segments = append(segments, fmt.Sprintf("\033[38;2;%d;%d;%dm%s %s", modC1[0], modC1[1], modC1[2], nfModel, gradModel))

	// Segment 2: Context
	var ctxStart, ctxEnd RGB
	if contextPct >= 75 {
		ctxStart, ctxEnd = pairOrDefault(cfg.Context.ColorHigh, RGB{251, 113, 133}, RGB{225, 29, 72})
	} else if contextPct >= 50 {
		ctxStart, ctxEnd = pairOrDefault(cfg.Context.ColorMed, RGB{251, 146, 60}, RGB{234, 88, 12})
	} else if contextPct >= 20 {
		ctxStart, ctxEnd = pairOrDefault(cfg.Context.ColorLow, RGB{250, 204, 21}, RGB{217, 119, 6})
	} else {
		ctxStart, ctxEnd = pairOrDefault(cfg.Context.ColorSafe, RGB{52, 211, 153}, RGB{110, 231, 183})
	}

	pillCtx := renderContextPill(cfg, contextPct, ctxStart, ctxEnd)
	if isNarrow {
		segments = append(segments, pillCtx)
	} else if isMedium {
		gradCtx := letterGradient(fmtContextIn, ctxStart, ctxEnd)
		segments = append(segments, fmt.Sprintf("%s %s", pillCtx, gradCtx))
	} else {
		gradCtx := letterGradient(fmtContextIn+"/"+formatContextLimit(maxContext), ctxStart, ctxEnd)
		segments = append(segments, fmt.Sprintf("%s %s", pillCtx, gradCtx))
	}

	// Segment 3: Cache
	var cacheStart, cacheEnd RGB
	var cacheText string
	if cachedIn == 0 {
		cacheStart, cacheEnd = pairOrDefault(cfg.Cache.ColorCold, RGB{148, 163, 184}, RGB{96, 165, 250})
		if isMedium {
			cacheText = "Cold(0%)"
		} else {
			cacheText = "Cache Cold(0%)"
		}
	} else {
		if hitRate >= 75 {
			cacheStart, cacheEnd = pairOrDefault(cfg.Cache.ColorHigh, RGB{16, 185, 129}, RGB{52, 211, 153})
		} else if hitRate >= 50 {
			cacheStart, cacheEnd = pairOrDefault(cfg.Cache.ColorMed, RGB{132, 204, 22}, RGB{163, 230, 53})
		} else {
			cacheStart, cacheEnd = pairOrDefault(cfg.Cache.ColorLow, RGB{245, 158, 11}, RGB{251, 191, 36})
		}
		if isNarrow {
			cacheText = fmt.Sprintf("%s%%", formatRound0(hitRate))
		} else if isMedium {
			cacheText = fmt.Sprintf("%s(%s%%)", fmtCached, formatRound0(hitRate))
		} else {
			cacheText = fmt.Sprintf("Cache %s(%s%%)", fmtCached, formatRound0(hitRate))
		}
	}
	gradCache := letterGradient(cacheText, cacheStart, cacheEnd)
	segments = append(segments, fmt.Sprintf("\033[38;2;%d;%d;%dm%s %s", cacheStart[0], cacheStart[1], cacheStart[2], iconCacheHeat, gradCache))

	// Segment 4: Tokens Spent & Cost
	costStr := "<$0.001"
	if turnCostEst >= 0.001 {
		costStr = fmt.Sprintf("$%.3f", turnCostEst)
	}
	spentText := fmt.Sprintf("%s(%s)", fmtSpent, costStr)
	if isNarrow {
		spentText = costStr
	}
	costC1 := rgbOrDefault(cfg.Cost.ColorStart, RGB{192, 132, 252})
	costC2 := rgbOrDefault(cfg.Cost.ColorEnd, RGB{244, 114, 182})
	gradSpent := letterGradient(spentText, costC1, costC2)
	segments = append(segments, fmt.Sprintf("\033[38;2;%d;%d;%dm%s %s", costC1[0], costC1[1], costC1[2], nfCoin, gradSpent))

	// Segment 5: Weekly Quota
	if !isMedium && hasFracWk {
		wkText := strings.TrimSpace(fmt.Sprintf("%s%% %s", formatRound0(fracWk), timeWk))
		wkC1 := rgbOrDefault(cfg.QuotaWeekly.ColorStart, RGB{147, 197, 253})
		wkC2 := rgbOrDefault(cfg.QuotaWeekly.ColorEnd, RGB{96, 165, 250})
		gradWk := letterGradient(wkText, wkC1, wkC2)
		segments = append(segments, fmt.Sprintf("\033[38;2;%d;%d;%dm%s %s", wkC1[0], wkC1[1], wkC1[2], nfCal, gradWk))
	}

	// Segment 6: 5-Hour Quota
	if hasFrac5h {
		f5hText := strings.TrimSpace(fmt.Sprintf("%s%% %s", formatRound0(frac5h), time5h))
		if isNarrow {
			f5hText = fmt.Sprintf("%s%%", formatRound0(frac5h))
		}
		f5hC1 := rgbOrDefault(cfg.Quota5h.ColorStart, RGB{253, 186, 116})
		f5hC2 := rgbOrDefault(cfg.Quota5h.ColorEnd, RGB{249, 115, 22})
		grad5h := letterGradient(f5hText, f5hC1, f5hC2)
		segments = append(segments, fmt.Sprintf("\033[38;2;%d;%d;%dm%s %s", f5hC1[0], f5hC1[1], f5hC1[2], nfClock, grad5h))
	}

	delimiter := fmt.Sprintf(" %s%s%s ", cDim, plSep, cReset)
	if cfg.Chime.ShowInStatusline {
		chimeSeg := renderChimeSegment(cfg)
		if strings.EqualFold(cfg.Chime.Position, "first") {
			segments = append([]string{chimeSeg}, segments...)
		} else {
			segments = append(segments, chimeSeg)
		}
	}
	titleSeq := ""
	if baseDir != "" {
		titleSeq = fmt.Sprintf("\033]0;AGY: %s\a", sanitizeTerminalTitle(baseDir))
	}
	return fmt.Sprintf("%s %s ", titleSeq, strings.Join(segments, delimiter)), baseDir
}

func sanitizeTerminalTitle(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func isChimeWaiting() bool {
	home, err := os.UserHomeDir()
	if err != nil {
		return false
	}
	statePath := filepath.Join(home, ".gemini", "antigravity-cli", ".chime_state.json")
	raw, err := os.ReadFile(statePath)
	if err != nil {
		return false
	}
	var st struct {
		Waiting bool `json:"waiting"`
	}
	if err := json.Unmarshal(raw, &st); err != nil {
		return false
	}
	return st.Waiting
}

func renderChimeSegment(cfg Config) string {
	enabled := true
	if cfg.Chime.Enabled != nil {
		enabled = *cfg.Chime.Enabled
	}
	var icon string
	var col RGB
	if !enabled {
		icon = strOrDefault(cfg.Chime.IconDisabled, "\uf1f6")
		col = rgbOrDefault(cfg.Chime.ColorDisabled, RGB{100, 116, 139})
	} else if isChimeWaiting() {
		icon = strOrDefault(cfg.Chime.IconWaiting, "\U000f116b")
		col = rgbOrDefault(cfg.Chime.ColorWaiting, RGB{250, 204, 21})
	} else {
		icon = strOrDefault(cfg.Chime.IconEnabled, "\uf0f3")
		col = rgbOrDefault(cfg.Chime.ColorEnabled, RGB{52, 211, 153})
	}
	return fmt.Sprintf("\033[38;2;%d;%d;%dm%s\033[0m", col[0], col[1], col[2], icon)
}

func runStatusline() {
	rawBytes, err := io.ReadAll(os.Stdin)
	if err != nil {
		return
	}
	if os.Getenv("VT_STATUSLINE_DUMP") == "1" {
		_ = os.WriteFile(filepath.Join(os.TempDir(), "vt_statusline_payload.json"), rawBytes, 0o600)
	}
	cfg := loadConfig()
	rendered, baseDir := renderStatusline(string(rawBytes), cfg)
	if rendered == "" {
		return
	}
	if baseDir != "" {
		setTerminalTitleOS(baseDir)
	}
	_, _ = os.Stdout.WriteString(rendered)
}
