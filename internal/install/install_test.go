package install_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/cdayz/agents-setup/internal/install"
)

func TestRunCreatesSettings(t *testing.T) {
	dir := t.TempDir()
	paths, err := install.Run(install.Options{Dir: dir})
	require.NoError(t, err)
	require.Equal(t, []string{filepath.Join(dir, ".claude", "settings.json")}, paths)

	raw, err := os.ReadFile(filepath.Join(dir, ".claude", "settings.json"))
	require.NoError(t, err)
	require.Contains(t, string(raw), "agentctl hook pretool-use")
	require.Contains(t, string(raw), "agentctl setup --quiet")
	require.Contains(t, string(raw), "agentctl guard secrets")
	require.Contains(t, string(raw), "agentctl statusline")
	require.Contains(t, string(raw), `"sandbox"`, "fresh installs include the sandbox block")
}

func TestRunIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	opts := install.Options{Dir: dir}
	_, err := install.Run(opts)
	require.NoError(t, err)
	_, err = install.Run(opts)
	require.NoError(t, err)
}

func TestRunMergesIntoManagedSettingsPreservingForeignKeys(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, ".claude", "settings.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(target), 0o750))
	require.NoError(t, os.WriteFile(target, []byte(`{
  "model": "haiku",
  "sandbox": {"enabled": true},
  "hooks": {
    "PreToolUse": [{"hooks": [{"command": "agentctl hook pretool-use"}]}]
  },
  "statusLine": {"command": "obsolete"}
}`), 0o600))

	_, err := install.Run(install.Options{Dir: dir})
	require.NoError(t, err)

	var doc map[string]any
	raw, err := os.ReadFile(target)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(raw, &doc))

	require.Equal(t, "haiku", doc["model"], "unrelated keys are preserved")
	require.NotNil(t, doc["sandbox"], "sandbox block survives the merge")

	hooks := doc["hooks"].(map[string]any)
	pre := hooks["PreToolUse"].([]any)[0].(map[string]any)["hooks"].([]any)[0].(map[string]any)
	require.Contains(t, pre["command"].(string), "agentctl hook pretool-use")
}

func TestRunRefusesForeignSettings(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, ".claude", "settings.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(target), 0o755))
	require.NoError(t, os.WriteFile(target, []byte(`{"permissions":{"allow":["Bash(ls:*)"]}}`), 0o644))

	_, err := install.Run(install.Options{Dir: dir})
	require.ErrorIs(t, err, install.ErrForeignSettings)

	raw, err := os.ReadFile(target)
	require.NoError(t, err)
	require.Contains(t, string(raw), "Bash(ls:*)", "foreign settings must stay untouched")
}

func TestRunForceOverwritesForeignSettings(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, ".claude", "settings.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(target), 0o755))
	require.NoError(t, os.WriteFile(target, []byte(`{"model":"haiku"}`), 0o644))

	_, err := install.Run(install.Options{Dir: dir, Force: true})
	require.NoError(t, err)

	raw, err := os.ReadFile(target)
	require.NoError(t, err)
	require.Contains(t, string(raw), "agentctl hook pretool-use")
}

func TestDryRunWritesNothing(t *testing.T) {
	dir := t.TempDir()
	paths, err := install.Run(install.Options{Dir: dir, DryRun: true})
	require.NoError(t, err)
	require.Len(t, paths, 1)

	_, err = os.Stat(paths[0])
	require.True(t, os.IsNotExist(err))
}

func TestPlanReportsChangedThenUpToDate(t *testing.T) {
	dir := t.TempDir()
	opts := install.Options{Dir: dir, Color: false}

	plan, err := install.Plan(opts)
	require.NoError(t, err)
	require.True(t, plan.Changed)
	require.Contains(t, plan.Diff, "+")

	_, err = install.Run(opts)
	require.NoError(t, err)

	plan, err = install.Plan(opts)
	require.NoError(t, err)
	require.False(t, plan.Changed, "second run must be a no-op")
	require.Empty(t, plan.Diff)
}

func TestRunGlobalMergesAndUnionsPermissions(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	target := filepath.Join(home, ".claude", "settings.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(target), 0o750))
	require.NoError(t, os.WriteFile(target, []byte(`{
  "apiKeyHelper": "/Users/x/helper.sh",
  "env": {"ANTHROPIC_BASE_URL": "https://api.z.ai"},
  "model": "haiku",
  "permissions": {"allow": ["Bash(ls:*)"], "deny": ["Read(~/.ssh/**)"]},
  "sandbox": {"enabled": true, "filesystem": {"allowWrite": ["~/custom-cache"]}, "network": {"allowedDomains": ["internal.corp"]}}
}`), 0o600))

	paths, err := install.Run(install.Options{Global: true})
	require.NoError(t, err)
	require.Equal(t, []string{target}, paths)

	raw, err := os.ReadFile(target)
	require.NoError(t, err)
	var doc map[string]any
	require.NoError(t, json.Unmarshal(raw, &doc))
	require.Equal(t, "/Users/x/helper.sh", doc["apiKeyHelper"], "apiKeyHelper preserved")
	require.Equal(t, "https://api.z.ai", doc["env"].(map[string]any)["ANTHROPIC_BASE_URL"], "env preserved")
	require.Equal(t, "haiku", doc["model"], "model preserved")

	perms := doc["permissions"].(map[string]any)
	allow := perms["allow"].([]any)
	require.Contains(t, allow, "Bash(ls:*)", "existing allow entries stay first")
	require.Contains(t, allow, "Bash(rg:*)", "template allow entries are unioned")

	sandbox := doc["sandbox"].(map[string]any)
	fs := sandbox["filesystem"].(map[string]any)
	writePaths := fs["allowWrite"].([]any)
	require.Contains(t, writePaths, "~/custom-cache", "existing cache paths survive")
	require.Contains(t, writePaths, "~/Library/Caches", "whole caches dir is unioned in")
	require.Contains(t, writePaths, "~/.cache", "shared cache dir is unioned in")
	readPaths := fs["allowRead"].([]any)
	require.Contains(t, readPaths, "~/go/bin", "go tools dir is unioned in")
	require.Contains(t, readPaths, "~/.config/gh", "gh config is readable so the credential helper authenticates pushes")
	require.Contains(t, readPaths, "~/.ssh/known_hosts", "known_hosts is readable so SSH host keys verify")
	require.Contains(t, readPaths, "~/Library/Application Support/rex/agent/**", "rex ssh-agent socket is reachable so SSH pushes use the agent keys")
	domains := sandbox["network"].(map[string]any)["allowedDomains"].([]any)
	require.Contains(t, domains, "internal.corp", "existing network domains survive")
	require.Contains(t, domains, "proxy.golang.org", "go proxy domain is unioned in")

	backup, err := os.ReadFile(target + ".agentctl-backup")
	require.NoError(t, err)
	require.Contains(t, string(backup), "apiKeyHelper")
}

func TestRunGlobalIsIdempotent(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")

	_, err := install.Run(install.Options{Global: true})
	require.NoError(t, err)
	_, err = install.Run(install.Options{Global: true})
	require.NoError(t, err)

	raw, err := os.ReadFile(filepath.Join(home, ".claude", "settings.json"))
	require.NoError(t, err)
	require.Equal(t, 1, strings.Count(string(raw), `"Bash(rg:*)"`), "union must not duplicate entries")
}

func TestRunGlobalPreservesForeignHooksAndReplacesOwned(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	target := filepath.Join(home, ".claude", "settings.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(target), 0o750))
	require.NoError(t, os.WriteFile(target, []byte(`{
  "hooks": {
    "PreToolUse": [
      {"matcher": "Bash", "hooks": [{"type": "command", "command": "~/.local/bin/agentctl hook pretool-use"}]},
      {"matcher": "Bash", "hooks": [{"type": "command", "command": "/usr/bin/custom-lint"}]}
    ],
    "SessionStart": [
      {"hooks": [{"type": "command", "command": "rex attach --hook"}]}
    ]
  }
}`), 0o600))

	_, err := install.Run(install.Options{Global: true})
	require.NoError(t, err)

	raw, err := os.ReadFile(target)
	require.NoError(t, err)
	var doc map[string]any
	require.NoError(t, json.Unmarshal(raw, &doc))
	hooks := doc["hooks"].(map[string]any)

	start := hookCommands(hooks["SessionStart"].([]any))
	require.Contains(t, start, "rex attach --hook", "foreign SessionStart hook survives")
	require.Contains(t, start, "~/.local/bin/agentctl setup --quiet", "memory enforcement hook joins it")

	pre := hookCommands(hooks["PreToolUse"].([]any))
	require.Contains(t, pre, "/usr/bin/custom-lint", "foreign PreToolUse hook survives")
	require.Equal(t, 2, len(pre), "agentctl-owned group is replaced, the foreign one kept")
}

func hookCommands(groups []any) []string {
	var out []string
	for _, group := range groups {
		g, _ := group.(map[string]any)
		hooks, _ := g["hooks"].([]any)
		for _, h := range hooks {
			hook, _ := h.(map[string]any)
			if cmd, _ := hook["command"].(string); cmd != "" {
				out = append(out, cmd)
			}
		}
	}
	return out
}

func TestRunGlobalFreshHomeWritesTemplate(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")

	_, err := install.Run(install.Options{Global: true})
	require.NoError(t, err)

	raw, err := os.ReadFile(filepath.Join(home, ".claude", "settings.json"))
	require.NoError(t, err)
	require.Contains(t, string(raw), `"sandbox"`)
	require.Contains(t, string(raw), "agentctl statusline")
}
