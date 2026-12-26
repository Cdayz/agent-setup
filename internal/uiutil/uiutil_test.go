package uiutil_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/cdayz/agents-setup/internal/uiutil"
)

func TestBarRendersFilledAndEmptySegments(t *testing.T) {
	require.Equal(t, "████░░░░░░", uiutil.Bar(40, 10))
	require.Equal(t, "░░░░░░░░░░", uiutil.Bar(0, 10))
	require.Equal(t, "██████████", uiutil.Bar(100, 10))
	require.Equal(t, "██████████", uiutil.Bar(140, 10), "over 100 clamps to full")
	require.Equal(t, "█████████░", uiutil.Bar(94.4, 10), "rounds to nearest segment")
	require.Equal(t, "░░░░░░░░░░", uiutil.Bar(-5, 10), "negative clamps to empty")
}

func TestColorForPercentUsesThresholds(t *testing.T) {
	require.Equal(t, "\033[32m", uiutil.ColorForPercent(10))
	require.Equal(t, "\033[33m", uiutil.ColorForPercent(60))
	require.Equal(t, "\033[1;31m", uiutil.ColorForPercent(90))
}

func TestHumanizeRemaining(t *testing.T) {
	now := time.UnixMilli(1798500000000)
	require.Equal(t, "now", uiutil.HumanizeRemaining(now.Add(-time.Minute), now))
	require.Equal(t, "<1m", uiutil.HumanizeRemaining(now.Add(30*time.Second), now))
	require.Equal(t, "12m", uiutil.HumanizeRemaining(now.Add(12*time.Minute), now))
	require.Equal(t, "2h5m", uiutil.HumanizeRemaining(now.Add(2*time.Hour+5*time.Minute), now))
	require.Equal(t, "6d3h", uiutil.HumanizeRemaining(now.Add(6*24*time.Hour+3*time.Hour), now))
}
