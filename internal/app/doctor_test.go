package app_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/cdayz/agents-setup/internal/app"
)

func lookPathStub(found map[string]bool) func(string) (string, error) {
	return func(name string) (string, error) {
		if found[name] {
			return "/usr/bin/" + name, nil
		}
		return "", errors.New("not found")
	}
}

func TestDoctorRowsMarkFoundAndMissing(t *testing.T) {
	rows := app.DoctorRows(lookPathStub(map[string]bool{"rg": true, "fd": true, "git": true}), "darwin")

	byName := map[string]app.Check{}
	for _, r := range rows {
		byName[r.Name] = r
	}
	require.True(t, byName["rg"].Found)
	require.True(t, byName["rg"].Required)
	require.False(t, byName["gitleaks"].Found)
	require.False(t, byName["gitleaks"].Required)
	require.NotContains(t, byName, "secret-tool", "linux-only check stays off darwin")
}

func TestDoctorRowsIncludeSecretToolOnLinux(t *testing.T) {
	rows := app.DoctorRows(lookPathStub(nil), "linux")
	byName := map[string]app.Check{}
	for _, r := range rows {
		byName[r.Name] = r
	}
	require.Contains(t, byName, "secret-tool")
	require.True(t, byName["secret-tool"].Required)
}

func TestTokenSummaryPicksLastOkSource(t *testing.T) {
	require.Equal(t, "keychain", app.TokenSummary([]string{"token_command: failed: boom", "keychain: ok"}))
	require.Equal(t, "ANTHROPIC_AUTH_TOKEN", app.TokenSummary([]string{"ANTHROPIC_AUTH_TOKEN: ok"}))
	require.Equal(t, "", app.TokenSummary([]string{"ANTHROPIC_AUTH_TOKEN: empty"}))
}
