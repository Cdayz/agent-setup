// Package install scaffolds agentctl wiring into a target repository.
package install

import (
	"bytes"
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
      "Bash(make:*)",
      "Bash(uv:*)",
      "Bash(pre-commit run:*)",
      "Bash(prek run:*)"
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
      "allowRead": [
        "~/go/pkg/mod",
        "~/Library/Caches/go-build",
        "~/Library/Caches/uv",
        "~/.local/share/uv",
        "~/.cache/pre-commit",
        "~/.cache/prek"
      ],
      "allowWrite": [
        "~/go/pkg/mod",
        "~/Library/Caches/go-build",
        "~/.cache",
        "~/Library/Caches/uv",
        "~/.local/share/uv",
        "~/.cache/pre-commit",
        "~/.cache/prek"
      ]
    },
    "network": {
      "allowLocalBinding": true,
      "allowAllUnixSockets": false,
      "allowedDomains": [
        "pypi.org",
        "files.pythonhosted.org",
        "astral.sh",
        "github.com",
        "codeload.github.com",
        "objects.githubusercontent.com"
      ]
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
	Color  bool
}

// InstallPlan is the result of evaluating an install without writing it.
type InstallPlan struct {
	Target        string
	Content       []byte
	Diff          string
	Changed       bool
	BackupPath    string
	BackupContent []byte
}

// Plan evaluates the install for a target and renders a colored diff
// against the current content.
func Plan(opts Options) (InstallPlan, error) {
	target, err := resolveTarget(opts)
	if err != nil {
		return InstallPlan{}, err
	}

	raw, readErr := os.ReadFile(target) // #nosec G304 -- operator-selected target
	var out []byte
	switch {
	case readErr != nil:
		out = []byte(settingsTemplate)
	case opts.Global:
		if out, err = mergeOrKeep(raw); err != nil {
			return InstallPlan{}, fmt.Errorf("%s: %w", target, err)
		}
	case strings.Contains(string(raw), hookCommand):
		if out, err = mergeOrKeep(raw); err != nil {
			return InstallPlan{}, fmt.Errorf("%s: %w", target, err)
		}
	case opts.Force:
		out = []byte(settingsTemplate)
	default:
		return InstallPlan{}, fmt.Errorf("%s: %w", target, ErrForeignSettings)
	}

	plan := InstallPlan{
		Target:  target,
		Content: out,
		Changed: readErr != nil || !bytes.Equal(raw, out),
		Diff:    Diff(target, rawOrEmpty(raw, readErr), out, opts.Color),
	}
	if opts.Global && readErr == nil && plan.Changed {
		plan.BackupPath = target + ".agentctl-backup"
		plan.BackupContent = raw
	}
	return plan, nil
}

func rawOrEmpty(raw []byte, readErr error) []byte {
	if readErr != nil {
		return nil
	}
	return raw
}

// sections pulls the managed blocks out of the embedded template.
func sections() (hooks, statusLine, permissions, sandbox json.RawMessage, err error) {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal([]byte(settingsTemplate), &doc); err != nil {
		return nil, nil, nil, nil, fmt.Errorf("embedded template: %w", err)
	}
	return doc["hooks"], doc["statusLine"], doc["permissions"], doc["sandbox"], nil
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

// mergeOrKeep merges the managed blocks into raw, but keeps the original
// bytes when the merge is semantically a no-op — so re-running install on
// an up-to-date file neither rewrites nor reformats it.
func mergeOrKeep(raw []byte) ([]byte, error) {
	merged, err := mergePreserving(raw)
	if err != nil {
		return nil, err
	}
	if jsonEqualBytes(raw, merged) {
		return raw, nil
	}
	return merged, nil
}

// mergePreserving rewrites only the managed blocks (hooks, statusLine) and
// unions permissions plus sandbox caches/network domains; every other
// top-level key survives untouched.
func mergePreserving(raw []byte) ([]byte, error) {
	hooks, statusLine, permissions, sandbox, err := sections()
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
	if merged, err := mergeSandbox(doc["sandbox"], sandbox); err != nil {
		return nil, err
	} else if merged != nil {
		doc["sandbox"] = merged
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

// mergeSandbox unions the cache and network-domain arrays from the template
// into an existing sandbox block. An absent block becomes the template.
func mergeSandbox(existing, template json.RawMessage) (json.RawMessage, error) {
	if len(template) == 0 {
		return existing, nil
	}
	if len(existing) == 0 {
		return template, nil
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(existing, &doc); err != nil {
		return nil, fmt.Errorf("existing sandbox: %w", err)
	}
	var tmpl map[string]json.RawMessage
	if err := json.Unmarshal(template, &tmpl); err != nil {
		return nil, fmt.Errorf("template sandbox: %w", err)
	}

	var fs map[string]json.RawMessage
	if raw, ok := doc["filesystem"]; ok {
		if err := json.Unmarshal(raw, &fs); err != nil {
			return nil, fmt.Errorf("existing sandbox.filesystem: %w", err)
		}
	} else {
		fs = map[string]json.RawMessage{}
	}
	var tmplFs map[string]json.RawMessage
	if raw, ok := tmpl["filesystem"]; ok {
		if err := json.Unmarshal(raw, &tmplFs); err != nil {
			return nil, fmt.Errorf("template sandbox.filesystem: %w", err)
		}
	}
	for _, key := range []string{"allowRead", "allowWrite"} {
		_, inExisting := fs[key]
		_, inTemplate := tmplFs[key]
		if !inExisting && !inTemplate {
			continue // neither side declares it — do not inject an empty array
		}
		merged, err := unionArray(fs[key], tmplFs[key])
		if err != nil {
			return nil, fmt.Errorf("sandbox.filesystem.%s: %w", key, err)
		}
		encoded, _ := json.Marshal(merged)
		fs[key] = encoded
	}
	fsEncoded, err := json.Marshal(fs)
	if err != nil {
		return nil, err
	}
	doc["filesystem"] = fsEncoded

	var net map[string]json.RawMessage
	if raw, ok := doc["network"]; ok {
		if err := json.Unmarshal(raw, &net); err != nil {
			return nil, fmt.Errorf("existing sandbox.network: %w", err)
		}
	} else {
		net = map[string]json.RawMessage{}
	}
	var tmplNet map[string]json.RawMessage
	if raw, ok := tmpl["network"]; ok {
		if err := json.Unmarshal(raw, &tmplNet); err != nil {
			return nil, fmt.Errorf("template sandbox.network: %w", err)
		}
	}
	_, inNet := net["allowedDomains"]
	_, inTmplNet := tmplNet["allowedDomains"]
	if inNet || inTmplNet {
		merged, err := unionArray(net["allowedDomains"], tmplNet["allowedDomains"])
		if err != nil {
			return nil, fmt.Errorf("sandbox.network.allowedDomains: %w", err)
		}
		encoded, _ := json.Marshal(merged)
		net["allowedDomains"] = encoded
	}
	netEncoded, err := json.Marshal(net)
	if err != nil {
		return nil, err
	}
	doc["network"] = netEncoded

	return json.MarshalIndent(doc, "", "  ")
}

// jsonEqualBytes compares two JSON documents semantically (key order and
// whitespace insensitive).
func jsonEqualBytes(a, b []byte) bool {
	var av, bv any
	if json.Unmarshal(a, &av) != nil || json.Unmarshal(b, &bv) != nil {
		return false
	}
	ac, aerr := json.Marshal(av)
	bc, berr := json.Marshal(bv)
	if aerr != nil || berr != nil {
		return false
	}
	return bytes.Equal(ac, bc)
}

// unionArray merges two JSON string arrays, existing entries first, deduped.
func unionArray(existing, extra json.RawMessage) ([]string, error) {
	var base []string
	if len(existing) > 0 {
		if err := json.Unmarshal(existing, &base); err != nil {
			return nil, err
		}
	}
	var add []string
	if len(extra) > 0 {
		if err := json.Unmarshal(extra, &add); err != nil {
			return nil, err
		}
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(base)+len(add))
	for _, s := range base {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	for _, s := range add {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out, nil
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

// Run applies the plan: writes the settings file (and the global backup
// when one is planned). Dry-run resolves and returns the target only.
func Run(opts Options) ([]string, error) {
	plan, err := Plan(opts)
	if err != nil {
		return nil, err
	}
	if opts.DryRun {
		return []string{plan.Target}, nil
	}
	if plan.BackupPath != "" {
		if err := os.WriteFile(plan.BackupPath, plan.BackupContent, 0o600); err != nil {
			return nil, fmt.Errorf("write backup: %w", err)
		}
	}
	if err := os.MkdirAll(filepath.Dir(plan.Target), 0o750); err != nil {
		return nil, fmt.Errorf("create .claude dir: %w", err)
	}
	if err := os.WriteFile(plan.Target, plan.Content, 0o600); err != nil {
		return nil, fmt.Errorf("write settings: %w", err)
	}
	return []string{plan.Target}, nil
}
