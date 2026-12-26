package install

import (
	"fmt"
	"strings"

	"github.com/cdayz/agents-setup/internal/uiutil"
)

const (
	diffDel  = "\033[31m"
	diffAdd  = "\033[32m"
	diffHunk = "\033[36m"
)

type opKind byte

const (
	opEqual opKind = ' '
	opDel   opKind = '-'
	opAdd   opKind = '+'
)

type diffOp struct {
	kind opKind
	text string
	a, b int // 1-based line numbers; 0 on the side the line is missing from
}

// Diff renders a unified diff between the current and proposed content,
// colorized unless color is false. Identical content yields an empty diff.
func Diff(name string, current, proposed []byte, color bool) string {
	hunks := groupHunks(diffOps(splitLines(current), splitLines(proposed)), 3)
	if len(hunks) == 0 {
		return ""
	}
	var b strings.Builder
	currentHeader := "--- " + name + " (current)"
	proposedHeader := "+++ " + name + " (proposed)"
	if color {
		currentHeader = uiutil.Dim + currentHeader + uiutil.Reset
		proposedHeader = uiutil.Dim + proposedHeader + uiutil.Reset
	}
	fmt.Fprintln(&b, currentHeader)
	fmt.Fprintln(&b, proposedHeader)
	for _, hunk := range hunks {
		aStart, aCount, bStart, bCount := hunkCounts(hunk)
		header := fmt.Sprintf("@@ -%d,%d +%d,%d @@", aStart, aCount, bStart, bCount)
		if color {
			header = diffHunk + header + uiutil.Reset
		}
		fmt.Fprintln(&b, header)
		for _, o := range hunk {
			line := string(o.kind) + o.text
			if color {
				switch o.kind {
				case opDel:
					line = diffDel + line + uiutil.Reset
				case opAdd:
					line = diffAdd + line + uiutil.Reset
				}
			}
			fmt.Fprintln(&b, line)
		}
	}
	return b.String()
}

func splitLines(raw []byte) []string {
	s := strings.TrimRight(string(raw), "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

// diffOps walks the LCS table emitting equal/delete/add operations with
// line numbers from both sides.
func diffOps(a, b []string) []diffOp {
	n, m := len(a), len(b)
	lcs := make([][]int, n+1)
	for i := range lcs {
		lcs[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else if lcs[i+1][j] >= lcs[i][j+1] {
				lcs[i][j] = lcs[i+1][j]
			} else {
				lcs[i][j] = lcs[i][j+1]
			}
		}
	}
	ops := make([]diffOp, 0, n+m)
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case a[i] == b[j]:
			ops = append(ops, diffOp{kind: opEqual, text: a[i], a: i + 1, b: j + 1})
			i++
			j++
		case lcs[i+1][j] >= lcs[i][j+1]:
			ops = append(ops, diffOp{kind: opDel, text: a[i], a: i + 1})
			i++
		default:
			ops = append(ops, diffOp{kind: opAdd, text: b[j], b: j + 1})
			j++
		}
	}
	for ; i < n; i++ {
		ops = append(ops, diffOp{kind: opDel, text: a[i], a: i + 1})
	}
	for ; j < m; j++ {
		ops = append(ops, diffOp{kind: opAdd, text: b[j], b: j + 1})
	}
	return ops
}

func groupHunks(ops []diffOp, context int) [][]diffOp {
	var changed []int
	for i, o := range ops {
		if o.kind != opEqual {
			changed = append(changed, i)
		}
	}
	if len(changed) == 0 {
		return nil
	}
	var groups [][]int
	group := []int{changed[0]}
	for _, c := range changed[1:] {
		if c-group[len(group)-1] <= 2*context+1 {
			group = append(group, c)
		} else {
			groups = append(groups, group)
			group = []int{c}
		}
	}
	groups = append(groups, group)

	hunks := make([][]diffOp, 0, len(groups))
	for _, g := range groups {
		start := max(0, g[0]-context)
		end := min(len(ops), g[len(g)-1]+context+1)
		hunks = append(hunks, ops[start:end])
	}
	return hunks
}

func hunkCounts(hunk []diffOp) (aStart, aCount, bStart, bCount int) {
	for _, o := range hunk {
		if o.a > 0 {
			if aStart == 0 {
				aStart = o.a
			}
			aCount++
		}
		if o.b > 0 {
			if bStart == 0 {
				bStart = o.b
			}
			bCount++
		}
	}
	return aStart, aCount, bStart, bCount
}
