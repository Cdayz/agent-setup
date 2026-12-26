// Package statusline renders the one-line status from neutral inputs.
package statusline

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/cdayz/agents-setup/internal/harness"
	"github.com/cdayz/agents-setup/internal/uiutil"
	"github.com/cdayz/agents-setup/internal/usage"
)

type Options struct {
	Width     int
	TermWidth int
	Now       time.Time
	NoColor   bool
	EmptyHint string
	Home      string
	ShowCost  bool
}

func Render(info harness.StatusInfo, u usage.Usage, opts Options) string {
	if opts.TermWidth <= 0 {
		return renderAt(info, u, opts, fitParams{barWidth: opts.Width})
	}
	ladder := fitLadder(opts)
	for _, p := range ladder {
		line := renderAt(info, u, opts, p)
		if visibleLen(line) <= opts.TermWidth {
			return line
		}
	}
	return renderAt(info, u, opts, ladder[len(ladder)-1])
}

// fitParams is one rung of the degradation ladder: each step gives up some
// detail until the line fits the terminal; the mini rung keeps every segment
// identifiable at 1-2 characters instead of dropping it.
type fitParams struct {
	barWidth int
	dir      dirMode
	dropHint bool
	dropCost bool
	dropWeek bool
	mini     bool
}

type dirMode int

const (
	dirFull dirMode = iota
	dirAbbreviated
	dirBase
	dirInitial
)

func fitLadder(opts Options) []fitParams {
	base := max(opts.Width, 3)
	narrow := max(base-2, 3)
	return []fitParams{
		{barWidth: base},
		{barWidth: base, dropHint: true},
		{barWidth: base, dropHint: true, dropCost: true},
		{barWidth: base, dir: dirAbbreviated, dropHint: true, dropCost: true},
		{barWidth: narrow, dir: dirAbbreviated, dropHint: true, dropCost: true},
		{barWidth: 3, dir: dirAbbreviated, dropHint: true, dropCost: true, dropWeek: true},
		{barWidth: 3, dir: dirBase, dropHint: true, dropCost: true, dropWeek: true},
		{barWidth: 1, dir: dirInitial, dropHint: true, dropCost: true, mini: true},
	}
}

func renderAt(info harness.StatusInfo, u usage.Usage, opts Options, p fitParams) string {
	parts := []string{modelSegment(info, p.mini)}
	if info.ContextPercent != nil {
		parts = append(parts, windowSegment(usage.Window{Label: "ctx", UsedPercent: *info.ContextPercent}, opts, p))
	}
	for _, w := range u.Windows {
		if p.dropWeek && !p.mini && w.Label == "week" {
			continue
		}
		parts = append(parts, windowSegment(w, opts, p))
	}
	if info.Dir != "" {
		parts = append(parts, dirSegment(info.Dir, opts.Home, p.dir))
	}
	if info.GitBranch != "" {
		branch := info.GitBranch
		if p.mini {
			branch = firstRune(branch)
		} else if info.GitDirty > 0 {
			branch += fmt.Sprintf(" ±%d", info.GitDirty)
		}
		parts = append(parts, branch)
	}
	if opts.ShowCost && !p.dropCost && info.CostUSD != nil {
		cost := fmt.Sprintf("$%.2f", *info.CostUSD)
		if opts.NoColor {
			parts = append(parts, cost)
		} else {
			parts = append(parts, uiutil.Dim+cost+uiutil.Reset)
		}
	}
	if len(u.Windows) == 0 && opts.EmptyHint != "" && !p.dropHint {
		if opts.NoColor {
			parts = append(parts, opts.EmptyHint)
		} else {
			parts = append(parts, uiutil.Dim+opts.EmptyHint+uiutil.Reset)
		}
	}
	return strings.Join(parts, " | ")
}

func firstRune(s string) string {
	for _, r := range s {
		return string(r)
	}
	return s
}

// dirSegment shortens the path progressively: tilde form, an abbreviation
// that keeps every level identifiable (~/S/p/agents-setup), the bare
// basename, and finally a one-letter hint.
func dirSegment(dir, home string, mode dirMode) string {
	if home != "" && strings.HasPrefix(dir, home+"/") {
		dir = "~" + strings.TrimPrefix(dir, home)
	}
	switch mode {
	case dirAbbreviated:
		return abbreviateDir(dir)
	case dirBase:
		return "~/" + filepath.Base(dir)
	case dirInitial:
		return "~" + firstRune(filepath.Base(dir))
	default:
		return dir
	}
}

// abbreviateDir cuts every path component except the last to its first
// letter: ~/Sources/pet-projects/agents-setup → ~/S/p/agents-setup.
func abbreviateDir(path string) string {
	segments := strings.Split(path, "/")
	var b strings.Builder
	for i, part := range segments {
		switch {
		case i == 0:
			b.WriteString(part) // the "~" head or an empty root
		case part == "":
			// trailing or doubled slash - skip
		case i == len(segments)-1:
			b.WriteString("/")
			b.WriteString(part)
		default:
			b.WriteString("/")
			b.WriteString(firstRune(part))
		}
	}
	return b.String()
}

func modelSegment(info harness.StatusInfo, mini bool) string {
	model := info.Model
	if model == "" {
		model = "unknown"
	}
	if info.Effort != "" && !mini {
		model += " (" + info.Effort + ")"
	}
	return model
}

// miniLabel compresses a window label to its first rune: ctx→c, 5h→5,
// week→w.
func miniLabel(label string) string {
	return firstRune(label)
}

func windowSegment(w usage.Window, opts Options, p fitParams) string {
	percent := min(max(w.UsedPercent, 0), 100)
	bar := uiutil.Bar(percent, p.barWidth)
	percentText := fmt.Sprintf("%d%%", int(percent+0.5))
	remaining := ""
	if !w.ResetsAt.IsZero() && !p.mini {
		remaining = uiutil.HumanizeRemaining(w.ResetsAt, opts.Now)
	}
	label := w.Label
	if p.mini {
		mark := miniLabel(label)
		if opts.NoColor {
			return mark + bar + percentText
		}
		color := uiutil.ColorForPercent(percent)
		return mark + color + bar + percentText + uiutil.Reset
	}
	if opts.NoColor {
		if remaining == "" {
			return fmt.Sprintf("%s [%s] %s", label, bar, percentText)
		}
		return fmt.Sprintf("%s [%s] %s %s", label, bar, percentText, remaining)
	}
	color := uiutil.ColorForPercent(percent)
	var b strings.Builder
	b.WriteString(label)
	b.WriteString(" ")
	b.WriteString(color)
	b.WriteString(bar)
	b.WriteString(uiutil.Reset)
	b.WriteString(" ")
	b.WriteString(color)
	b.WriteString(percentText)
	b.WriteString(uiutil.Reset)
	if remaining != "" {
		b.WriteString(" ")
		b.WriteString(uiutil.Dim)
		b.WriteString(remaining)
		b.WriteString(uiutil.Reset)
	}
	return b.String()
}

// visibleLen counts runes outside ANSI escape sequences, since colored
// segments occupy only their visible width in the terminal.
func visibleLen(s string) int {
	n := 0
	inAnsi := false
	for _, r := range s {
		switch {
		case inAnsi:
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
				inAnsi = false
			}
		case r == '\x1b':
			inAnsi = true
		default:
			n++
		}
	}
	return n
}
