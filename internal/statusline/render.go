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
	MaxLines  int
	Now       time.Time
	NoColor   bool
	EmptyHint string
	Home      string
	ShowCost  bool
}

// maxLines is how many rows the line may wrap into; 0 or less means one.
func (o Options) maxLines() int {
	return max(o.MaxLines, 1)
}

func Render(info harness.StatusInfo, u usage.Usage, opts Options) string {
	if opts.TermWidth <= 0 {
		return strings.Join(renderParts(info, u, opts, fitParams{barWidth: opts.Width}), " | ")
	}
	ladder := fitLadder(opts)
	if opts.maxLines() > 1 {
		for _, p := range ladder {
			if lines, ok := barRows(info, u, opts, p, opts.TermWidth); ok {
				return strings.Join(lines, "\n")
			}
		}
	}
	for _, p := range ladder {
		parts := renderParts(info, u, opts, p)
		if rowWidth(parts) <= opts.TermWidth {
			return strings.Join(parts, " | ")
		}
	}
	parts := renderParts(info, u, opts, ladder[len(ladder)-1])
	if opts.maxLines() > 1 {
		return strings.Join(rowText(greedyRows(parts, opts.TermWidth)), "\n")
	}
	return strings.Join(parts, " | ")
}

// rowText joins each row's segments into one rendered line.
func rowText(rows [][]string) []string {
	out := make([]string, len(rows))
	for i, row := range rows {
		out[i] = strings.Join(row, " | ")
	}
	return out
}

// barRows splits the line into two rows: the model and every progress bar
// stay on the first row — bars never slide to the second — while dir,
// branch, and cost move to the second. The bars absorb the leftover width
// so the first row spans it fully, and the second row is centered.
func barRows(info harness.StatusInfo, u usage.Usage, opts Options, p fitParams, width int) ([]string, bool) {
	top := renderBarParts(info, u, opts, p)
	bottom := renderRestParts(info, u, opts, p)
	bars := len(top) - 1
	if rowWidth(top) > width || rowWidth(bottom) > width || bars == 0 {
		return nil, false
	}
	fill := p
	fill.barWidth += (width - rowWidth(top)) / bars
	line2 := strings.Join(bottom, " | ")
	if pad := (width - visibleLen(line2)) / 2; pad > 0 {
		// U+2800 renders as a blank cell but is not a unicode space, so
		// the harness cannot trim it off the row head the way it strips
		// plain spaces.
		line2 = strings.Repeat("\u2800", pad) + line2
	}
	return []string{strings.Join(renderBarParts(info, u, opts, fill), " | "), line2}, true
}

// rowWidth is the visible width a row of segments takes once joined.
func rowWidth(row []string) int {
	if len(row) == 0 {
		return 0
	}
	w := 0
	for _, part := range row {
		w += visibleLen(part)
	}
	return w + 3*(len(row)-1) // segments join with " | "
}

// greedyRows packs segments into as few rows of width as possible; it backs
// the case where no balanced cut fits.
func greedyRows(parts []string, width int) [][]string {
	var rows [][]string
	cur := []string(nil)
	for _, part := range parts {
		cur = append(cur, part)
		if len(cur) > 1 && rowWidth(cur) > width {
			cur = cur[:len(cur)-1]
			rows = append(rows, cur)
			cur = []string{part}
		}
	}
	return append(rows, cur)
}

// fitParams is one rung of the degradation ladder: each step gives up some
// detail until the line fits the terminal; the mini rung keeps every segment
// as a bare number — one-char label plus percent — instead of dropping it.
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

func renderParts(info harness.StatusInfo, u usage.Usage, opts Options, p fitParams) []string {
	return append(renderBarParts(info, u, opts, p), renderRestParts(info, u, opts, p)...)
}

// renderBarParts is the model plus every segment that carries a progress
// bar; on a wrapped layout they all stay on the first row.
func renderBarParts(info harness.StatusInfo, u usage.Usage, opts Options, p fitParams) []string {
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
	return parts
}

// renderRestParts is everything without a bar: dir, branch, cost, hint.
func renderRestParts(info harness.StatusInfo, u usage.Usage, opts Options, p fitParams) []string {
	var parts []string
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
	return parts
}

func firstRune(s string) string {
	for _, r := range s {
		return string(r)
	}
	return s
}

// dirSegment shortens the path progressively: tilde form, an abbreviation
// that keeps every level identifiable (~/S/p/agents-setup), the bare
// basename, and finally a one-letter hint (dot-folders keep two: ~.c).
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
		return "~" + initial(filepath.Base(dir))
	default:
		return dir
	}
}

// abbreviateDir cuts every path component except the last to its first
// letter: ~/Sources/pet-projects/agents-setup → ~/S/p/agents-setup. A
// leading dot keeps the letter after it, so ~/.claude stays readable.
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
			b.WriteString(initial(part))
		}
	}
	return b.String()
}

// initial shortens a name to its first letter; a name starting with a dot
// keeps the letter after it, since a bare dot identifies nothing.
func initial(name string) string {
	if strings.HasPrefix(name, ".") && len(name) > 1 {
		return "." + firstRune(name[1:])
	}
	return firstRune(name)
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
	percentText := fmt.Sprintf("%d%%", int(percent+0.5))
	remaining := ""
	if !w.ResetsAt.IsZero() && !p.mini {
		remaining = uiutil.HumanizeRemaining(w.ResetsAt, opts.Now)
	}
	if p.mini {
		mark := miniLabel(w.Label)
		if opts.NoColor {
			return mark + percentText
		}
		color := uiutil.ColorForPercent(percent)
		return mark + color + percentText + uiutil.Reset
	}
	bar := uiutil.Bar(percent, p.barWidth)
	label := w.Label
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
