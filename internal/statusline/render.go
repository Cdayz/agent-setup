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
	Home      string
	ShowCost  bool
}

func Render(info harness.StatusInfo, u usage.Usage, opts Options) string {
	parts := []string{modelSegment(info)}
	if info.ContextPercent != nil {
		parts = append(parts, windowSegment(usage.Window{Label: "ctx", UsedPercent: *info.ContextPercent}, opts))
	}
	for _, w := range u.Windows {
		parts = append(parts, windowSegment(w, opts))
	}
	if info.Dir != "" {
		parts = append(parts, dirSegment(info.Dir, opts.Home))
	}
	if info.GitBranch != "" {
		branch := info.GitBranch
		if info.GitDirty > 0 {
			branch += fmt.Sprintf(" ±%d", info.GitDirty)
		}
		parts = append(parts, branch)
	}
	if opts.ShowCost && info.CostUSD != nil {
		cost := fmt.Sprintf("$%.2f", *info.CostUSD)
		if opts.NoColor {
			parts = append(parts, cost)
		} else {
			parts = append(parts, uiutil.Dim+cost+uiutil.Reset)
		}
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

func dirSegment(dir, home string) string {
	if home != "" && strings.HasPrefix(dir, home+"/") {
		dir = "~" + strings.TrimPrefix(dir, home)
	}
	return dir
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
	if opts.NoColor {
		if w.ResetsAt.IsZero() {
			return fmt.Sprintf("%s [%s] %s", w.Label, bar, percentText)
		}
		return fmt.Sprintf("%s [%s] %s resets %s", w.Label, bar, percentText, uiutil.HumanizeRemaining(w.ResetsAt, opts.Now))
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
	if !w.ResetsAt.IsZero() {
		b.WriteString(" ")
		b.WriteString(uiutil.Dim)
		b.WriteString("resets ")
		b.WriteString(uiutil.HumanizeRemaining(w.ResetsAt, opts.Now))
		b.WriteString(uiutil.Reset)
	}
	return b.String()
}
