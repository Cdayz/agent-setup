package statusline_test

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/require"

	"github.com/cdayz/agents-setup/internal/harness"
	"github.com/cdayz/agents-setup/internal/statusline"
	"github.com/cdayz/agents-setup/internal/usage"
)

var renderNow = time.UnixMilli(1798500000000)

func sampleWindows() usage.Usage {
	return usage.Usage{Windows: []usage.Window{
		{Label: "5h", UsedPercent: 41.6, ResetsAt: renderNow.Add(2 * time.Hour)},
		{Label: "week", UsedPercent: 12, ResetsAt: renderNow.Add(6 * 24 * time.Hour)},
	}}
}

func plainOptions() statusline.Options {
	return statusline.Options{Width: 10, Now: renderNow, NoColor: true}
}

func TestRenderModelWithEffort(t *testing.T) {
	line := statusline.Render(harness.StatusInfo{Model: "GLM-5", Effort: "high"}, sampleWindows(), plainOptions())
	require.True(t, strings.HasPrefix(line, "GLM-5 (high) | "), line)
}

func TestRenderWithoutEffortOmitsParentheses(t *testing.T) {
	line := statusline.Render(harness.StatusInfo{Model: "GLM-5"}, sampleWindows(), plainOptions())
	require.True(t, strings.HasPrefix(line, "GLM-5 | "), line)
}

func TestRenderUsageSegments(t *testing.T) {
	line := statusline.Render(harness.StatusInfo{Model: "GLM-5"}, sampleWindows(), plainOptions())
	require.Contains(t, line, "5h [████░░░░░░] 42% 2h0m")
	require.Contains(t, line, "week [█░░░░░░░░░] 12% 6d0h")
	require.Contains(t, line, " | ")
	require.NotContains(t, line, "resets")
}

func TestRenderColorsUsageByThreshold(t *testing.T) {
	line := statusline.Render(harness.StatusInfo{Model: "GLM-5"}, sampleWindows(), statusline.Options{Width: 10, Now: renderNow})
	require.Contains(t, line, "\033[32m", "under 50% is green")

	hot := usage.Usage{Windows: []usage.Window{{Label: "5h", UsedPercent: 90, ResetsAt: renderNow.Add(time.Hour)}}}
	line = statusline.Render(harness.StatusInfo{Model: "GLM-5"}, hot, statusline.Options{Width: 10, Now: renderNow})
	require.Contains(t, line, "\033[1;31m", "over 80% is bold red")
}

func TestRenderNoColorStripsANSI(t *testing.T) {
	line := statusline.Render(harness.StatusInfo{Model: "GLM-5"}, sampleWindows(), plainOptions())
	require.NotContains(t, line, "\033[")
}

func TestRenderEmptyUsageShowsHint(t *testing.T) {
	line := statusline.Render(harness.StatusInfo{Model: "GLM-5"}, usage.Usage{}, statusline.Options{Width: 10, Now: renderNow, NoColor: true, EmptyHint: "run agentctl quota refresh"})
	require.Contains(t, line, "run agentctl quota refresh")
	require.NotContains(t, line, "[")
}

func TestRenderWorkdirShortensHome(t *testing.T) {
	info := harness.StatusInfo{Model: "GLM-5", Dir: "/Users/cdayz/Sources/agents-setup"}
	line := statusline.Render(info, usage.Usage{}, statusline.Options{Width: 10, Now: renderNow, NoColor: true, Home: "/Users/cdayz"})
	require.Contains(t, line, " | ~/Sources/agents-setup")
}

func TestRenderGitBranchAndDirty(t *testing.T) {
	info := harness.StatusInfo{Model: "GLM-5", GitBranch: "master", GitDirty: 3}
	line := statusline.Render(info, usage.Usage{}, statusline.Options{Width: 10, Now: renderNow, NoColor: true})
	require.Contains(t, line, " | master ±3")
}

func TestRenderGitBranchClean(t *testing.T) {
	info := harness.StatusInfo{Model: "GLM-5", GitBranch: "master"}
	line := statusline.Render(info, usage.Usage{}, statusline.Options{Width: 10, Now: renderNow, NoColor: true})
	require.Contains(t, line, " | master")
	require.NotContains(t, line, "±")
}

func TestRenderContextAndCostSegments(t *testing.T) {
	ctx := 42.0
	cost := 0.153
	info := harness.StatusInfo{Model: "GLM-5", ContextPercent: &ctx, CostUSD: &cost}
	line := statusline.Render(info, usage.Usage{}, statusline.Options{Width: 10, Now: renderNow, NoColor: true, ShowCost: true})
	require.Contains(t, line, "ctx [████░░░░░░] 42% |", "context window has no reset time")
	require.Contains(t, line, "$0.15")
}

func TestRenderCostHiddenWithoutFlag(t *testing.T) {
	cost := 0.153
	info := harness.StatusInfo{Model: "GLM-5", CostUSD: &cost}
	line := statusline.Render(info, usage.Usage{}, statusline.Options{Width: 10, Now: renderNow, NoColor: true})
	require.NotContains(t, line, "$0.15")
}

func TestRenderSegmentOrder(t *testing.T) {
	ctx := 42.0
	info := harness.StatusInfo{
		Model:          "GLM-5",
		Effort:         "high",
		Dir:            "/repo",
		GitBranch:      "master",
		GitDirty:       2,
		ContextPercent: &ctx,
	}
	u := usage.Usage{Windows: []usage.Window{
		{Label: "5h", UsedPercent: 40, ResetsAt: renderNow.Add(time.Hour)},
		{Label: "week", UsedPercent: 10, ResetsAt: renderNow.Add(48 * time.Hour)},
	}}
	line := statusline.Render(info, u, statusline.Options{Width: 10, Now: renderNow, NoColor: true})

	modelIdx := strings.Index(line, "GLM-5")
	ctxIdx := strings.Index(line, "ctx ")
	fiveHourIdx := strings.Index(line, "5h ")
	weekIdx := strings.Index(line, "week ")
	dirIdx := strings.Index(line, "/repo")
	gitIdx := strings.Index(line, "master ±2")

	require.Greater(t, ctxIdx, modelIdx)
	require.Greater(t, fiveHourIdx, ctxIdx)
	require.Greater(t, weekIdx, fiveHourIdx)
	require.Greater(t, dirIdx, weekIdx)
	require.Greater(t, gitIdx, dirIdx)
}

func fullSample() (harness.StatusInfo, usage.Usage, statusline.Options) {
	ctx := 42.0
	cost := 0.153
	info := harness.StatusInfo{
		Model:          "GLM-5",
		Effort:         "high",
		Dir:            "/Users/cdayz/Sources/pet-projects/agents-setup",
		GitBranch:      "master",
		GitDirty:       3,
		ContextPercent: &ctx,
		CostUSD:        &cost,
	}
	opts := statusline.Options{
		Width: 10, Now: renderNow, NoColor: true, Home: "/Users/cdayz", ShowCost: true,
	}
	return info, sampleWindows(), opts
}

// fitRunes measures the line the way a terminal does: columns, not bytes
// (the bar fill runes are three bytes each).
func fitRunes(line string) int {
	return utf8.RuneCountInString(line)
}

func TestRenderWideTerminalKeepsEverything(t *testing.T) {
	info, u, opts := fullSample()
	opts.TermWidth = 300
	line := statusline.Render(info, u, opts)
	require.Contains(t, line, "~/Sources/pet-projects/agents-setup")
	require.Contains(t, line, "$0.15")
	require.Contains(t, line, "week")
}

func TestRenderTightTerminalDropsOptionalSegments(t *testing.T) {
	info, u, opts := fullSample()
	opts.TermWidth = 130
	line := statusline.Render(info, u, opts)
	require.LessOrEqual(t, fitRunes(line), 130, "line must fit the terminal")
	require.NotContains(t, line, "$0.15", "cost drops first")
	require.Contains(t, line, "~/S/p/agents-setup", "dir degrades to per-level initials plus the leaf")
	require.Contains(t, line, "week", "weekly window survives at this width")
}

func TestRenderCrushedTerminalDropsWeek(t *testing.T) {
	info, u, opts := fullSample()
	opts.TermWidth = 110
	line := statusline.Render(info, u, opts)
	require.LessOrEqual(t, fitRunes(line), 110, "line must fit the terminal")
	require.NotContains(t, line, "week", "weekly window drops last")
	require.Contains(t, line, "5h", "five-hour window stays")
}

func TestRenderMiniTerminalKeepsOneCharHints(t *testing.T) {
	info, u, opts := fullSample()
	opts.TermWidth = 45
	line := statusline.Render(info, u, opts)
	require.LessOrEqual(t, fitRunes(line), 45, "line must fit the terminal")
	require.Contains(t, line, "c░42%", "context window compresses to a one-char label")
	require.Contains(t, line, "w░12%", "weekly window comes back as a one-char hint")
	require.Contains(t, line, " ~a", "dir compresses to tilde plus first letter")
	require.Equal(t, "m", line[strings.LastIndex(line, "| ")+2:], "branch compresses to its first letter")
	require.NotContains(t, line, "(high)", "effort drops at the mini rung")
}

func TestTerminalWidthPrefersColumns(t *testing.T) {
	t.Setenv("COLUMNS", "120")
	require.Equal(t, 120, statusline.TerminalWidth())

	t.Setenv("COLUMNS", " 80 ")
	require.Equal(t, 80, statusline.TerminalWidth())
}
