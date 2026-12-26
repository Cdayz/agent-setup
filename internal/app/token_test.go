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
	"github.com/cdayz/agents-setup/internal/secretstore"
)

func stubEnv(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func okRunner(out string) app.TokenCommandRunner {
	return func(context.Context, string, time.Duration) (string, error) { return out, nil }
}

type fakeStore struct {
	token string
	err   error
	gets  int
}

func (s *fakeStore) Get(context.Context, secretstore.Ref) (string, error) {
	s.gets++
	return s.token, s.err
}

func (s *fakeStore) Set(context.Context, secretstore.Ref, string) error { return nil }

func (s *fakeStore) Delete(context.Context, secretstore.Ref) error { return nil }

func TestResolveQuotaTokenPrefersFileOverCommandAndEnv(t *testing.T) {
	path := filepath.Join(t.TempDir(), "token")
	require.NoError(t, os.WriteFile(path, []byte("  file-token\n"), 0o600))
	cfg := config.Quota{TokenFile: path, TokenCommand: "echo cmd-token"}

	got, _ := app.ResolveQuotaToken(cfg, stubEnv(map[string]string{"AGENTCTL_QUOTA_TOKEN": "env-token"}), time.Second, okRunner("cmd-token"), nil)
	require.Equal(t, "file-token", got)
}

func TestResolveQuotaTokenUsesTrimmedCommandOutput(t *testing.T) {
	cfg := config.Quota{TokenCommand: "echo tok"}
	got, _ := app.ResolveQuotaToken(cfg, stubEnv(nil), time.Second, okRunner("tok-123\n"), nil)
	require.Equal(t, "tok-123", got)
}

func TestResolveQuotaTokenFallsThroughFailingCommand(t *testing.T) {
	failing := func(context.Context, string, time.Duration) (string, error) { return "", errors.New("boom") }
	cfg := config.Quota{TokenCommand: "anything"}

	got, _ := app.ResolveQuotaToken(cfg, stubEnv(map[string]string{"AGENTCTL_QUOTA_TOKEN": "env-token"}), time.Second, failing, nil)
	require.Equal(t, "env-token", got)
}

func TestResolveQuotaTokenReadsKeychainWhenEnabled(t *testing.T) {
	store := &fakeStore{token: "kc-token"}
	cfg := config.Quota{TokenKeychain: true, TokenCommand: "ignored"}

	got, _ := app.ResolveQuotaToken(cfg, stubEnv(map[string]string{"ANTHROPIC_AUTH_TOKEN": "env"}), time.Second, okRunner(""), store)
	require.Equal(t, "kc-token", got)
	require.Equal(t, 1, store.gets)
}

func TestResolveQuotaTokenFallsThroughKeychainError(t *testing.T) {
	store := &fakeStore{err: errors.New("locked")}
	cfg := config.Quota{TokenKeychain: true}

	got, _ := app.ResolveQuotaToken(cfg, stubEnv(map[string]string{"AGENTCTL_QUOTA_TOKEN": "env"}), time.Second, okRunner(""), store)
	require.Equal(t, "env", got)
}

func TestResolveQuotaTokenSkipsKeychainWhenDisabled(t *testing.T) {
	store := &fakeStore{token: "kc-token"}
	cfg := config.Quota{}

	got, _ := app.ResolveQuotaToken(cfg, stubEnv(map[string]string{"AGENTCTL_QUOTA_TOKEN": "env"}), time.Second, okRunner(""), store)
	require.Equal(t, "env", got)
	require.Zero(t, store.gets)
}

func TestResolveQuotaTokenEnvOrderAndEmpty(t *testing.T) {
	both := stubEnv(map[string]string{"AGENTCTL_QUOTA_TOKEN": "a", "ANTHROPIC_AUTH_TOKEN": "b"})
	got, _ := app.ResolveQuotaToken(config.Quota{}, both, time.Second, okRunner(""), nil)
	require.Equal(t, "a", got)

	only := stubEnv(map[string]string{"ANTHROPIC_AUTH_TOKEN": "b"})
	got, _ = app.ResolveQuotaToken(config.Quota{}, only, time.Second, okRunner(""), nil)
	require.Equal(t, "b", got)

	got, _ = app.ResolveQuotaToken(config.Quota{}, stubEnv(nil), time.Second, okRunner(""), nil)
	require.Empty(t, got)
}

func TestResolveQuotaTokenTraceReportsFailures(t *testing.T) {
	failing := func(context.Context, string, time.Duration) (string, error) { return "", errors.New("boom") }
	store := &fakeStore{err: errors.New("locked")}
	cfg := config.Quota{TokenCommand: "x", TokenKeychain: true}

	_, trace := app.ResolveQuotaToken(cfg, stubEnv(nil), time.Second, failing, store)
	require.Contains(t, trace, "token_command: failed: boom")
	require.Contains(t, trace, "keychain: failed: locked")
	require.Contains(t, trace, "ANTHROPIC_AUTH_TOKEN: empty")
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

func TestKeychainRefDefaults(t *testing.T) {
	ref := app.KeychainRef(config.Quota{})
	require.Equal(t, "agentctl", ref.Service)
	require.Equal(t, "quota-token", ref.Account)

	ref = app.KeychainRef(config.Quota{KeychainService: "svc", KeychainAccount: "acc"})
	require.Equal(t, "svc", ref.Service)
	require.Equal(t, "acc", ref.Account)
}
