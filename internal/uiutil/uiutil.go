package uiutil

import (
	"fmt"
	"strings"
	"time"
)

const (
	Fill  = "█"
	Empty = "░"
	Reset = "\033[0m"
	Dim   = "\033[2m"
	Bold  = "\033[1m"
)

func Bar(percent float64, width int) string {
	clamped := min(max(percent, 0), 100)
	filled := int((clamped / 100 * float64(width)) + 0.5)
	return strings.Repeat(Fill, filled) + strings.Repeat(Empty, width-filled)
}

func ColorForPercent(percent float64) string {
	switch {
	case percent >= 80:
		return "\033[1;31m"
	case percent >= 50:
		return "\033[33m"
	default:
		return "\033[32m"
	}
}

// ColorForDecision maps a decision word to its ANSI color: deny is bold
// red, advise yellow, allow and rewrite green, anything else plain.
func ColorForDecision(decision string) string {
	switch decision {
	case "deny":
		return "\033[1;31m"
	case "advise":
		return "\033[33m"
	case "allow", "rewrite":
		return "\033[32m"
	default:
		return ""
	}
}

func HumanizeRemaining(target, now time.Time) string {
	d := target.Sub(now)
	if d <= 0 {
		return "now"
	}
	const day = 24 * time.Hour
	days := int(d / day)
	hours := int(d % day / time.Hour)
	minutes := int(d % time.Hour / time.Minute)
	switch {
	case days > 0:
		return fmt.Sprintf("%dd%dh", days, hours)
	case hours > 0:
		return fmt.Sprintf("%dh%dm", hours, minutes)
	case minutes > 0:
		return fmt.Sprintf("%dm", minutes)
	default:
		return "<1m"
	}
}
