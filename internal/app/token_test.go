package app_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/cdayz/agents-setup/internal/app"
	"github.com/cdayz/agents-setup/internal/config"
)

func stubEnv(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func okRunner(out string) app.TokenCommandRunner {
	return func(context.Context, string, time.Duration) (string, error) { return out, nil }
}

func TestResolveQuotaTokenPrefersFileOverCommandAndEnv(t *testing.T) {
	path := filepath.Join(t.TempDir(), "token")
	require.NoError(t, os.WriteFile(path, []byte("  file-token\n"), 0o600))
	cfg := config.Quota{TokenFile: path, TokenCommand: "echo cmd-token"}

	got := app.ResolveQuotaToken(cfg, stubEnv(map[string]string{"AGENTCTL_QUOTA_TOKEN": "env-token"}), time.Second, okRunner("cmd-token"))
	require.Equal(t, "file-token", got)
}

func TestResolveQuotaTokenUsesTrimmedCommandOutput(t *testing.T) {
	cfg := config.Quota{TokenCommand: "echo tok"}
	got := app.ResolveQuotaToken(cfg, stubEnv(nil), time.Second, okRunner("tok-123\n"))
	require.Equal(t, "tok-123", got)
}

func TestResolveQuotaTokenFallsThroughFailingCommand(t *testing.T) {
	failing := func(context.Context, string, time.Duration) (string, error) { return "", errors.New("boom") }
	cfg := config.Quota{TokenCommand: "anything"}

	got := app.ResolveQuotaToken(cfg, stubEnv(map[string]string{"AGENTCTL_QUOTA_TOKEN": "env-token"}), time.Second, failing)
	require.Equal(t, "env-token", got)
}

func TestResolveQuotaTokenFallsThroughEmptyCommandOutput(t *testing.T) {
	cfg := config.Quota{TokenCommand: "true"}

	got := app.ResolveQuotaToken(cfg, stubEnv(map[string]string{"ANTHROPIC_AUTH_TOKEN": "anthropic"}), time.Second, okRunner("  \n"))
	require.Equal(t, "anthropic", got)
}

func TestResolveQuotaTokenEnvOrderAndEmpty(t *testing.T) {
	both := stubEnv(map[string]string{"AGENTCTL_QUOTA_TOKEN": "a", "ANTHROPIC_AUTH_TOKEN": "b"})
	require.Equal(t, "a", app.ResolveQuotaToken(config.Quota{}, both, time.Second, okRunner("")))

	only := stubEnv(map[string]string{"ANTHROPIC_AUTH_TOKEN": "b"})
	require.Equal(t, "b", app.ResolveQuotaToken(config.Quota{}, only, time.Second, okRunner("")))

	require.Empty(t, app.ResolveQuotaToken(config.Quota{}, stubEnv(nil), time.Second, okRunner("")))
}

func TestRunTokenCommandExecutesShell(t *testing.T) {
	out, err := app.RunTokenCommand(context.Background(), "printf 'abc\\ndef'", time.Second)
	require.NoError(t, err)
	require.Equal(t, "abc\ndef", out)
}

func TestRunTokenCommandTimesOut(t *testing.T) {
	_, err := app.RunTokenCommand(context.Background(), "sleep 5", 100*time.Millisecond)
	require.Error(t, err)
}
