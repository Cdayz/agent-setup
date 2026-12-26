package install_test

import (
	"encoding/json"
	"os"
	"path/filepath"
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
