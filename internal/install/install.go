// Package install scaffolds agentctl wiring into a target repository.
package install

import (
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
}

// Run scaffolds .claude/settings.json into the target directory and returns
// the paths it wrote (or would write, in dry-run mode).
func Run(opts Options) ([]string, error) {
	dir := opts.Dir
	if dir == "" {
		dir = "."
	}
	target := filepath.Join(dir, ".claude", "settings.json")

	if raw, err := os.ReadFile(target); err == nil { // #nosec G304 -- target comes from the operator's command-line argument
		if !strings.Contains(string(raw), hookCommand) && !opts.Force {
			return nil, fmt.Errorf("%s: %w", target, ErrForeignSettings)
		}
	}

	if opts.DryRun {
		return []string{target}, nil
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		return nil, fmt.Errorf("create .claude dir: %w", err)
	}
	if err := os.WriteFile(target, []byte(settingsTemplate), 0o600); err != nil {
		return nil, fmt.Errorf("write settings: %w", err)
	}
	return []string{target}, nil
}
