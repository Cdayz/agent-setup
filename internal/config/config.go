// Package config locates and merges agentctl configuration files. Files
// earlier in the path list win.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/cdayz/agents-setup/internal/rules"
)

type Quota struct {
	BaseURL         string `json:"base_url,omitempty"`
	TokenFile       string `json:"token_file,omitempty"`
	TokenCommand    string `json:"token_command,omitempty"`
	TokenKeychain   bool   `json:"token_keychain,omitempty"`
	KeychainService string `json:"keychain_service,omitempty"`
	KeychainAccount string `json:"keychain_account,omitempty"`
	CachePath       string `json:"cache_path,omitempty"`
	TimeoutMs       int    `json:"timeout_ms,omitempty"`
}

type File struct {
	Defaults *bool        `json:"defaults,omitempty"`
	Rules    []rules.Rule `json:"rules,omitempty"`
	Audit    *bool        `json:"audit,omitempty"`
	Quota    *Quota       `json:"quota,omitempty"`
}

func Paths() []string {
	var paths []string
	if p := os.Getenv("AGENTCTL_CONFIG"); p != "" {
		paths = append(paths, p)
	}
	if projectDir := os.Getenv("CLAUDE_PROJECT_DIR"); projectDir != "" {
		paths = append(paths, filepath.Join(projectDir, ".claude", "agentctl.json"))
	}
	paths = append(paths, filepath.Join(".claude", "agentctl.json"))
	paths = append(paths, UserPaths()...)
	// Project rule files merge last: rule overrides are last-wins, and a
	// project carve-out must beat user-level rules.
	if projectDir := os.Getenv("CLAUDE_PROJECT_DIR"); projectDir != "" {
		paths = append(paths, filepath.Join(projectDir, "agentctl.rules.json"))
	}
	if rulesFile := os.Getenv("AGENTCTL_RULES"); rulesFile != "" {
		paths = append(paths, rulesFile)
	}
	return paths
}

// UserPaths lists user-level config locations in priority order: explicit
// XDG_CONFIG_HOME wins, then os.UserConfigDir (~/Library/Application Support
// on macOS), then the ~/.config default.
func UserPaths() []string {
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return []string{filepath.Join(xdg, "agentctl", "config.json")}
	}
	var paths []string
	userConfig := ""
	if userDir, err := os.UserConfigDir(); err == nil {
		userConfig = filepath.Join(userDir, "agentctl", "config.json")
		paths = append(paths, userConfig)
	}
	if home, err := os.UserHomeDir(); err == nil {
		xdgDefault := filepath.Join(home, ".config", "agentctl", "config.json")
		if xdgDefault != userConfig {
			paths = append(paths, xdgDefault)
		}
	}
	return paths
}

// EnsureTokenKeychain flips quota.token_keychain to true in the first
// existing user config, creating the last candidate otherwise. Unknown
// fields in the file are preserved.
func EnsureTokenKeychain(candidates []string) (string, error) {
	target := ""
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			target = p
			break
		}
	}
	if target == "" {
		if len(candidates) == 0 {
			return "", errors.New("no user config location available")
		}
		target = candidates[len(candidates)-1]
	}

	var doc map[string]json.RawMessage
	if raw, err := os.ReadFile(target); err == nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, &doc); err != nil {
			return "", fmt.Errorf("%s: %w", target, err)
		}
	}
	if doc == nil {
		doc = map[string]json.RawMessage{}
	}

	var quota map[string]json.RawMessage
	if q, ok := doc["quota"]; ok {
		if err := json.Unmarshal(q, &quota); err != nil {
			return "", fmt.Errorf("%s: quota: %w", target, err)
		}
	}
	if quota == nil {
		quota = map[string]json.RawMessage{}
	}
	quota["token_keychain"] = json.RawMessage("true")
	qraw, err := json.Marshal(quota)
	if err != nil {
		return "", fmt.Errorf("encode quota: %w", err)
	}
	doc["quota"] = qraw

	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return "", fmt.Errorf("encode config: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return "", fmt.Errorf("create config dir: %w", err)
	}
	if err := os.WriteFile(target, append(out, '\n'), 0o600); err != nil {
		return "", fmt.Errorf("write config: %w", err)
	}
	return target, nil
}

// PlanBaseURL derives the coding-plan base host from an ANTHROPIC_BASE_URL
// value by stripping the Anthropic-protocol path suffix (/api/anthropic).
func PlanBaseURL(anthropicBase string) string {
	base := strings.TrimRight(anthropicBase, "/")
	if rest, found := strings.CutSuffix(base, "/api/anthropic"); found {
		base = rest
	}
	return base
}

// Load merges the config files in order. A file that fails to parse is
// skipped and reported in the returned warnings — one broken file must not
// disable the rest of the configuration.
func Load(paths []string) (File, []string, error) {
	var out File
	var warnings []string
	index := map[string]int{}
	for _, p := range paths {
		raw, err := os.ReadFile(p) // #nosec G304 -- paths come from operator config locations
		if err != nil {
			continue
		}
		var f File
		if err := json.Unmarshal(raw, &f); err != nil {
			warnings = append(warnings, fmt.Sprintf("%s: %v", p, err))
			continue
		}
		if out.Defaults == nil {
			out.Defaults = f.Defaults
		}
		if out.Audit == nil {
			out.Audit = f.Audit
		}
		if out.Quota == nil {
			out.Quota = f.Quota
		}
		for _, r := range f.Rules {
			r.Source = labelForPath(p)
			if i, ok := index[r.ID]; ok {
				out.Rules[i] = r
				continue
			}
			index[r.ID] = len(out.Rules)
			out.Rules = append(out.Rules, r)
		}
	}
	return out, warnings, nil
}

// labelForPath names the config source for display. Rules merge last-wins,
// so the label tracks which file the surviving copy came from.
func labelForPath(p string) string {
	base := filepath.Base(p)
	switch {
	case strings.HasSuffix(p, "agentctl.rules.json"):
		return "project rules"
	case strings.Contains(p, ".claude"):
		return "project config"
	case strings.Contains(p, "agentctl"):
		return "user config"
	default:
		return base
	}
}
