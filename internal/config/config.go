// Package config locates and merges agentctl configuration files. Files
// earlier in the path list win.
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/cdayz/agents-setup/internal/rules"
)

type Quota struct {
	BaseURL      string `json:"base_url,omitempty"`
	TokenFile    string `json:"token_file,omitempty"`
	TokenCommand string `json:"token_command,omitempty"`
	CachePath    string `json:"cache_path,omitempty"`
	TimeoutMs    int    `json:"timeout_ms,omitempty"`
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
	if userDir, err := os.UserConfigDir(); err == nil {
		paths = append(paths, filepath.Join(userDir, "agentctl", "config.json"))
	}
	return paths
}

func Load(paths []string) (File, error) {
	var out File
	index := map[string]int{}
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var f File
		if err := json.Unmarshal(raw, &f); err != nil {
			return File{}, fmt.Errorf("%s: %w", p, err)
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
			if i, ok := index[r.ID]; ok {
				out.Rules[i] = r
				continue
			}
			index[r.ID] = len(out.Rules)
			out.Rules = append(out.Rules, r)
		}
	}
	return out, nil
}
