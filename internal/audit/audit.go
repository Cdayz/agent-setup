package audit

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Entry struct {
	Time      time.Time `json:"time"`
	SessionID string    `json:"session_id,omitempty"`
	ToolName  string    `json:"tool_name,omitempty"`
	Decision  string    `json:"decision,omitempty"`
	RuleID    string    `json:"rule_id,omitempty"`
	Detail    string    `json:"detail,omitempty"`
}

// Logger appends hook decisions to a local JSONL file. Recording is best
// effort and never fails the caller.
type Logger struct {
	path string
}

func New(path string) *Logger {
	return &Logger{path: path}
}

func Disabled() *Logger {
	return &Logger{}
}

func DefaultPath() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("locate cache dir: %w", err)
	}
	return filepath.Join(dir, "agentctl", "audit.jsonl"), nil
}

func (l *Logger) Record(e Entry) {
	if l == nil || l.path == "" {
		return
	}
	e.Time = time.Now()
	raw, err := json.Marshal(e)
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(l.path), 0o700); err != nil {
		return
	}
	f, err := os.OpenFile(l.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.Write(append(raw, '\n'))
}

// ReadAll returns every recorded entry in file order, skipping malformed
// lines.
func ReadAll(path string) ([]Entry, error) {
	raw, err := os.ReadFile(path) // #nosec G304 -- path is the operator-configured audit log
	if err != nil {
		return nil, err
	}
	var out []Entry
	for line := range strings.SplitSeq(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var e Entry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			continue
		}
		out = append(out, e)
	}
	return out, nil
}
