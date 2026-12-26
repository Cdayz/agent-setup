package statusline_test

import (
	"strings"
	"testing"
	"time"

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
	require.Contains(t, line, "5h [████░░░░░░] 42% resets 2h0m")
	require.Contains(t, line, "week [█░░░░░░░░░] 12% resets 6d0h")
	require.Contains(t, line, " | ")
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
	require.Contains(t, line, "ctx [████░░░░░░] 42%")
	require.NotContains(t, line, "ctx [████░░░░░░] 42% resets", "context window has no reset time")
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
