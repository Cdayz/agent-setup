package statusline

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/cdayz/agents-setup/internal/harness"
	"github.com/cdayz/agents-setup/internal/usage"
)

func TestAbbreviateDirKeepsLetterOfDotFolder(t *testing.T) {
	require.Equal(t, "~/.c/agents", abbreviateDir("~/.config/agents"))
	require.Equal(t, "~/.c/.a/work", abbreviateDir("~/.config/.agents/work"))
	require.Equal(t, "~/S/p/agents-setup", abbreviateDir("~/Sources/pet-projects/agents-setup"))
}

func TestInitialKeepsLetterOfDotName(t *testing.T) {
	require.Equal(t, ".c", initial(".claude"))
	require.Equal(t, "a", initial("agents"))
	require.Equal(t, ".", initial("."))
}

func barRowsSample() (harness.StatusInfo, usage.Usage, Options) {
	ctx := 42.0
	cost := 0.15
	info := harness.StatusInfo{
		Model: "GLM-5", Effort: "high", ContextPercent: &ctx, CostUSD: &cost,
		Dir: "/Users/cdayz/Sources/pet-projects/agents-setup", GitBranch: "master", GitDirty: 9,
	}
	u := usage.Usage{Windows: []usage.Window{
		{Label: "5h", UsedPercent: 41},
		{Label: "week", UsedPercent: 12},
	}}
	return info, u, Options{Width: 10, NoColor: true, Home: "/Users/cdayz"}
}

func TestBarRowsKeepsBarsOnFirstRowAndFillsWidth(t *testing.T) {
	info, u, opts := barRowsSample()
	p := fitLadder(opts)[0]
	rows, ok := barRows(info, u, opts, p, 130)
	require.True(t, ok)
	require.Len(t, rows, 2)

	top, bottom := rows[0], rows[1]
	require.Contains(t, top, "GLM-5")
	require.Contains(t, top, "ctx")
	require.Contains(t, top, "5h")
	require.Contains(t, top, "week")
	require.Contains(t, bottom, "~/Sources/pet-projects/agents-setup")
	require.Contains(t, bottom, "master")
	require.NotContains(t, bottom, "ctx", "bars never slide to the second row")

	require.LessOrEqual(t, visibleLen(top), 130)
	require.GreaterOrEqual(t, visibleLen(top), 128, "the bars absorb the slack")

	trimmed := strings.TrimLeft(bottom, "\u2800")
	require.Equal(t, (130-visibleLen(trimmed))/2, visibleLen(bottom)-visibleLen(trimmed), "the second row is centered")
}

func TestBarRowsRejectsRowsThatCannotFit(t *testing.T) {
	info, u, opts := barRowsSample()
	p := fitLadder(opts)[0]
	_, ok := barRows(info, u, opts, p, 20)
	require.False(t, ok, "neither row fits such a narrow width")
}
