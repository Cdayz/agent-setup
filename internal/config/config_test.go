package config_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/cdayz/agents-setup/internal/config"
)

func TestPlanBaseURLStripsAnthropicSuffix(t *testing.T) {
	require.Equal(t, "https://api.z.ai", config.PlanBaseURL("https://api.z.ai/api/anthropic"))
	require.Equal(t, "https://api.z.ai", config.PlanBaseURL("https://api.z.ai/api/anthropic/"))
	require.Equal(t, "https://api.z.ai", config.PlanBaseURL("https://api.z.ai"))
	require.Equal(t, "https://open.bigmodel.cn", config.PlanBaseURL("https://open.bigmodel.cn/api/anthropic"))
}

func clearConfigEnv(t *testing.T) {
	t.Helper()
	t.Setenv("AGENTCTL_CONFIG", "")
	t.Setenv("CLAUDE_PROJECT_DIR", "")
}

func TestPathsIncludesBothUserConfigLocations(t *testing.T) {
	clearConfigEnv(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")

	paths := config.Paths()
	require.Contains(t, paths, filepath.Join(home, ".config", "agentctl", "config.json"))
	if runtime.GOOS == "darwin" {
		require.Contains(t, paths, filepath.Join(home, "Library", "Application Support", "agentctl", "config.json"))
	}
}

func TestUserPathsHasNoDuplicates(t *testing.T) {
	clearConfigEnv(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")

	seen := map[string]bool{}
	for _, p := range config.UserPaths() {
		require.False(t, seen[p], "duplicate user path: %s", p)
		seen[p] = true
	}
}

func TestPathsSkipsDuplicateXDGLocation(t *testing.T) {
	clearConfigEnv(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))

	paths := config.Paths()
	xdg := filepath.Join(home, ".config", "agentctl", "config.json")
	count := 0
	for _, p := range paths {
		if p == xdg {
			count++
		}
	}
	require.Equal(t, 1, count, "XDG path must appear exactly once")
	require.NotContains(t, paths, filepath.Join(home, "Library", "Application Support", "agentctl", "config.json"))
}

func TestEnsureTokenKeychainCreatesMissingConfig(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "one", "config.json")
	second := filepath.Join(dir, "two", "config.json")

	path, err := config.EnsureTokenKeychain([]string{first, second})
	require.NoError(t, err)
	require.Equal(t, second, path, "default target is the last candidate")

	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	var f config.File
	require.NoError(t, json.Unmarshal(raw, &f))
	require.NotNil(t, f.Quota)
	require.True(t, f.Quota.TokenKeychain)
}

func TestEnsureTokenKeychainUpdatesFirstExisting(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "first.json")
	require.NoError(t, os.WriteFile(first, []byte(`{"defaults":false,"quota":{"base_url":"https://api.z.ai","token_keychain":false},"rules":[{"id":"x","disabled":true}]}`), 0o600))
	second := filepath.Join(dir, "second.json")

	path, err := config.EnsureTokenKeychain([]string{first, second})
	require.NoError(t, err)
	require.Equal(t, first, path)

	raw, _ := os.ReadFile(first)
	var doc map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(raw, &doc))
	require.JSONEq(t, `{"base_url":"https://api.z.ai","token_keychain":true}`, string(doc["quota"]))
	require.JSONEq(t, "false", string(doc["defaults"]))
	require.JSONEq(t, `[{"id":"x","disabled":true}]`, string(doc["rules"]))

	_, err = os.Stat(second)
	require.Error(t, err, "second candidate must not be created")
}
