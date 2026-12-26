package rules

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// seenState tracks which once-rules already fired for a session. Best effort:
// any IO error means the rule fires again.
type seenState struct {
	dir string
}

func newSeenState(dir string) *seenState {
	if dir == "" {
		if cacheDir, err := os.UserCacheDir(); err == nil {
			dir = filepath.Join(cacheDir, "agentctl", "once")
		}
	}
	if dir == "" {
		return nil
	}
	return &seenState{dir: dir}
}

func (s *seenState) seen(sessionID, ruleID string) bool {
	ids, err := s.read(sessionID)
	if err != nil {
		return false
	}
	return slices.Contains(ids, ruleID)
}

func (s *seenState) mark(sessionID, ruleID string) {
	ids, _ := s.read(sessionID)
	if slices.Contains(ids, ruleID) {
		return
	}
	ids = append(ids, ruleID)
	if s.dir == "" {
		return
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return
	}
	raw, err := json.Marshal(ids)
	if err != nil {
		return
	}
	_ = os.WriteFile(s.file(sessionID), raw, 0o600)
}

func (s *seenState) read(sessionID string) ([]string, error) {
	if s == nil || s.dir == "" {
		return nil, os.ErrNotExist
	}
	raw, err := os.ReadFile(s.file(sessionID))
	if err != nil {
		return nil, err
	}
	var ids []string
	return ids, json.Unmarshal(raw, &ids)
}

func (s *seenState) file(sessionID string) string {
	return filepath.Join(s.dir, safeName(sessionID)+".json")
}

func safeName(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '_', r == '-':
			return r
		default:
			return '-'
		}
	}, s)
}
