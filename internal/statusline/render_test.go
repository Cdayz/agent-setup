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
