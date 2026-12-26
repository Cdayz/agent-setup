package statusline

import (
	"os"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// TerminalWidth reports the width the status line should fit: COLUMNS first
// (Claude Code exports it for statusline commands and refreshes it on every
// run), then the controlling terminal, then 0 for unknown.
func TerminalWidth() int {
	if w := parseCols(os.Getenv("COLUMNS")); w > 0 {
		return w
	}
	return ttyWidth()
}

func ttyWidth() int {
	tty, err := os.Open("/dev/tty")
	if err != nil {
		return 0
	}
	defer tty.Close()
	ws, err := unix.IoctlGetWinsize(int(tty.Fd()), unix.TIOCGWINSZ)
	if err != nil || ws.Col <= 0 {
		return 0
	}
	return int(ws.Col)
}

func parseCols(raw string) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n <= 0 {
		return 0
	}
	return n
}
