// Package statusline renders the one-line status from neutral inputs.
package statusline

import (
	"fmt"
	"strings"
	"time"

	"github.com/cdayz/agents-setup/internal/harness"
	"github.com/cdayz/agents-setup/internal/uiutil"
	"github.com/cdayz/agents-setup/internal/usage"
)

type Options struct {
	Width     int
	Now       time.Time
	NoColor   bool
	EmptyHint string
}

func Render(info harness.StatusInfo, u usage.Usage, opts Options) string {
	parts := []string{modelSegment(info)}
	for _, w := range u.Windows {
		parts = append(parts, windowSegment(w, opts))
	}
	if len(u.Windows) == 0 && opts.EmptyHint != "" {
		if opts.NoColor {
			parts = append(parts, opts.EmptyHint)
		} else {
			parts = append(parts, uiutil.Dim+opts.EmptyHint+uiutil.Reset)
		}
	}
	return strings.Join(parts, " | ")
}

func modelSegment(info harness.StatusInfo) string {
	model := info.Model
	if model == "" {
		model = "unknown"
	}
	if info.Effort != "" {
		model += " (" + info.Effort + ")"
	}
	return model
}

func windowSegment(w usage.Window, opts Options) string {
	percent := min(max(w.UsedPercent, 0), 100)
	bar := uiutil.Bar(percent, opts.Width)
	percentText := fmt.Sprintf("%d%%", int(percent+0.5))
	remaining := uiutil.HumanizeRemaining(w.ResetsAt, opts.Now)
	if opts.NoColor {
		return fmt.Sprintf("%s [%s] %s resets %s", w.Label, bar, percentText, remaining)
	}
	color := uiutil.ColorForPercent(percent)
	var b strings.Builder
	b.WriteString(w.Label)
	b.WriteString(" ")
	b.WriteString(color)
	b.WriteString(bar)
	b.WriteString(uiutil.Reset)
	b.WriteString(" ")
	b.WriteString(color)
	b.WriteString(percentText)
	b.WriteString(uiutil.Reset)
	b.WriteString(" ")
	b.WriteString(uiutil.Dim)
	b.WriteString("resets ")
	b.WriteString(remaining)
	b.WriteString(uiutil.Reset)
	return b.String()
}
