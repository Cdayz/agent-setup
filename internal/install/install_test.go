package install_test

import (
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
}

func TestRunIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	opts := install.Options{Dir: dir}
	_, err := install.Run(opts)
	require.NoError(t, err)
	_, err = install.Run(opts)
	require.NoError(t, err)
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
