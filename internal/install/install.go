// Package install scaffolds agentctl wiring into a target repository.
package install

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// hookCommand doubles as the management marker: an existing settings file is
// only overwritten when it already routes hooks through agentctl.
const hookCommand = "agentctl hook pretool-use"

const settingsTemplate = `{
  "$schema": "https://json.schemastore.org/claude-code-settings.json",
  "permissions": {
    "allow": [
      "Read",
      "Glob",
      "Grep",
      "LSP",
      "Bash(rg:*)",
      "Bash(fd:*)",
      "Bash(ast-grep:*)",
      "Bash(ast-index:*)",
      "Bash(ls:*)",
      "Bash(tree:*)",
      "Bash(cat:*)",
      "Bash(head:*)",
      "Bash(tail:*)",
      "Bash(wc:*)",
      "Bash(jq:*)",
      "Bash(git status)",
      "Bash(git status:*)",
      "Bash(git diff:*)",
      "Bash(git log:*)",
      "Bash(git show:*)",
      "Bash(git branch)",
      "Bash(git rev-parse:*)",
      "Bash(go build:*)",
      "Bash(go vet:*)",
      "Bash(go test:*)",
      "Bash(go list:*)",
      "Bash(gofmt:*)",
      "Bash(staticcheck:*)",
      "Bash(agentctl:*)",
      "Bash(task:*)",
      "Bash(make:*)"
    ],
    "ask": [
      "Bash(git push:*)",
      "Bash(git reset:*)",
      "Bash(git rebase:*)",
      "Bash(gh pr create:*)",
      "Bash(gh pr merge:*)",
      "Bash(curl:*)",
      "Bash(wget:*)",
      "Bash(ssh:*)",
      "Bash(rm:*)",
      "Bash(mv:*)",
      "Bash(go get:*)",
      "Bash(go install:*)",
      "Bash(go run:*)",
      "Bash(npm:*)",
      "Bash(docker:*)"
    ],
    "deny": [
      "Read(.env)",
      "Read(.env.*)",
      "Read(**/.env)",
      "Read(**/.env.*)",
      "Read(**/*.pem)",
      "Read(**/*.key)",
      "Read(~/.ssh/**)",
      "Read(~/.aws/**)",
      "Read(~/.config/gcloud/**)",
      "Read(~/.gnupg/**)",
      "Read(~/.config/sops/**)",
      "Read(~/.kube/**)",
      "Read(~/.claude/settings.json)",
      "Read(~/.claude/.credentials.json)",
      "Bash(sudo:*)",
      "Bash(sudo)",
      "Bash(doas:*)",
      "Bash(security *)",
      "Bash(sudo security *)",
      "Bash(git push --force:*)",
      "Bash(git push -f:*)",
      "Bash(chmod -R 777:*)"
    ]
  },
  "sandbox": {
    "enabled": true,
    "autoAllowBashIfSandboxed": true,
    "filesystem": {
      "allowWrite": [
        "~/go/pkg/mod",
        "~/Library/Caches/go-build",
        "~/.cache"
      ]
    },
    "network": {
      "allowLocalBinding": true,
      "allowAllUnixSockets": false
    }
  },
  "hooks": {
    "PreToolUse": [
      {
        "matcher": "Bash|Grep|Edit|Write|MultiEdit|NotebookEdit",
        "hooks": [
          {
            "type": "command",
            "command": "~/.local/bin/agentctl hook pretool-use",
            "timeout": 10
          }
        ]
      }
    ],
    "PostToolUse": [
      {
        "matcher": "Write|Edit|MultiEdit|NotebookEdit",
        "hooks": [
          {
            "type": "command",
            "command": "~/.local/bin/agentctl guard secrets",
            "timeout": 30
          }
        ]
      }
    ]
  },
  "statusLine": {
    "type": "command",
    "command": "~/.local/bin/agentctl statusline",
    "padding": 0,
    "refreshInterval": 10
  }
}
`

var ErrForeignSettings = errors.New("existing .claude/settings.json is not managed by agentctl — pass --force to overwrite")

type Options struct {
	Dir    string
	Force  bool
	DryRun bool
	Global bool
}

// sections pulls the managed blocks out of the embedded template.
func sections() (hooks, statusLine, permissions json.RawMessage, err error) {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal([]byte(settingsTemplate), &doc); err != nil {
		return nil, nil, nil, fmt.Errorf("embedded template: %w", err)
	}
	return doc["hooks"], doc["statusLine"], doc["permissions"], nil
}

func resolveTarget(opts Options) (string, error) {
	if !opts.Global {
		dir := opts.Dir
		if dir == "" {
			dir = "."
		}
		return filepath.Join(dir, ".claude", "settings.json"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home: %w", err)
	}
	return filepath.Join(home, ".claude", "settings.json"), nil
}

// mergePreserving rewrites only the managed blocks (hooks, statusLine) and
// unions permissions; every other top-level key survives untouched.
func mergePreserving(raw []byte) ([]byte, error) {
	hooks, statusLine, permissions, err := sections()
	if err != nil {
		return nil, err
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	doc["hooks"] = hooks
	doc["statusLine"] = statusLine
	doc["permissions"], err = unionPermissions(doc["permissions"], permissions)
	if err != nil {
		return nil, err
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

// unionPermissions merges the template's allow/ask/deny entries into the
// existing block, keeping existing entries first and deduplicating.
func unionPermissions(existing, template json.RawMessage) (json.RawMessage, error) {
	out := map[string]json.RawMessage{}
	if len(existing) > 0 {
		if err := json.Unmarshal(existing, &out); err != nil {
			return nil, fmt.Errorf("existing permissions: %w", err)
		}
	}
	var tmpl map[string]json.RawMessage
	if err := json.Unmarshal(template, &tmpl); err != nil {
		return nil, fmt.Errorf("template permissions: %w", err)
	}
	for _, key := range []string{"allow", "ask", "deny"} {
		var rules []string
		if raw, ok := out[key]; ok {
			if err := json.Unmarshal(raw, &rules); err != nil {
				return nil, fmt.Errorf("existing permissions.%s: %w", key, err)
			}
		}
		var templateRules []string
		if raw, ok := tmpl[key]; ok {
			if err := json.Unmarshal(raw, &templateRules); err != nil {
				return nil, fmt.Errorf("template permissions.%s: %w", key, err)
			}
		}
		seen := map[string]bool{}
		for _, r := range rules {
			seen[r] = true
		}
		for _, r := range templateRules {
			if !seen[r] {
				seen[r] = true
				rules = append(rules, r)
			}
		}
		encoded, err := json.Marshal(rules)
		if err != nil {
			return nil, err
		}
		out[key] = encoded
	}
	encoded, err := json.Marshal(out)
	if err != nil {
		return nil, err
	}
	return encoded, nil
}

// Run scaffolds agentctl wiring. Project mode writes .claude/settings.json
// in the target directory; --global merges into ~/.claude/settings.json,
// preserving every key it does not manage and writing a .agentctl-backup
// next to the file before the first change.
func Run(opts Options) ([]string, error) {
	target, err := resolveTarget(opts)
	if err != nil {
		return nil, err
	}

	raw, readErr := os.ReadFile(target) // #nosec G304 -- operator-selected target
	var out []byte
	switch {
	case readErr != nil:
		out = []byte(settingsTemplate)
	case opts.Global:
		if out, err = mergePreserving(raw); err != nil {
			return nil, fmt.Errorf("%s: %w", target, err)
		}
	case strings.Contains(string(raw), hookCommand):
		if out, err = mergePreserving(raw); err != nil {
			return nil, fmt.Errorf("%s: %w", target, err)
		}
	case opts.Force:
		out = []byte(settingsTemplate)
	default:
		return nil, fmt.Errorf("%s: %w", target, ErrForeignSettings)
	}

	if opts.DryRun {
		return []string{target}, nil
	}
	if readErr == nil && opts.Global {
		if err := os.WriteFile(target+".agentctl-backup", raw, 0o600); err != nil {
			return nil, fmt.Errorf("write backup: %w", err)
		}
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		return nil, fmt.Errorf("create .claude dir: %w", err)
	}
	if err := os.WriteFile(target, out, 0o600); err != nil {
		return nil, fmt.Errorf("write settings: %w", err)
	}
	return []string{target}, nil
}
