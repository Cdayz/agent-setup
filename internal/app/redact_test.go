package app_test

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/cdayz/agents-setup/internal/app"
	"github.com/cdayz/agents-setup/internal/audit"
)

func redactDeps(t *testing.T, stdin string) (app.Deps, *bytes.Buffer) {
	t.Helper()
	deps, stdout := testDeps(t, stdin, fixedUsage{})
	return deps, stdout
}

func TestRunRedactMasksSecretsAndKeepsShape(t *testing.T) {
	deps, stdout := redactDeps(t, `{"session_id":"r","tool_name":"Bash","tool_response":{"stdout":"token = AKIAABCDEFGHIJKLMNOP","stderr":""}}`)
	require.NoError(t, deps.RunRedact(context.Background()))

	out := stdout.String()
	require.Contains(t, out, `"updatedToolOutput":`)
	require.Contains(t, out, "[REDACTED aws-access-key]")
	require.NotContains(t, out, "AKIAABCDEFGHIJKLMNOP")
	require.Contains(t, out, `"stderr":""`, "response shape survives the rewrite")
	require.Contains(t, out, "masked 1 secret(s)")
}

func TestRunRedactSilentOnCleanOutput(t *testing.T) {
	deps, stdout := redactDeps(t, `{"session_id":"r","tool_name":"Bash","tool_response":{"stdout":"all clean","stderr":""}}`)
	require.NoError(t, deps.RunRedact(context.Background()))
	require.Empty(t, stdout.String())
}

func TestRunRedactSurvivesNonJSONResponse(t *testing.T) {
	deps, stdout := redactDeps(t, `{"session_id":"r","tool_name":"Bash","tool_response":"plain error text"}`)
	require.NoError(t, deps.RunRedact(context.Background()))
	require.Empty(t, stdout.String())
}

func TestRunRedactWritesAudit(t *testing.T) {
	deps, _ := redactDeps(t, `{"session_id":"r","tool_name":"Bash","tool_response":{"stdout":"token = AKIAABCDEFGHIJKLMNOP","stderr":""}}`)
	deps.AuditPath = filepath.Join(t.TempDir(), "audit.jsonl")
	// re-enable the logger for this test — testDeps disables audit
	deps.Audit = audit.New(deps.AuditPath)

	require.NoError(t, deps.RunRedact(context.Background()))
	entries, err := audit.ReadAll(deps.AuditPath)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.Equal(t, "redact", entries[0].Decision)
	require.Equal(t, "secret-redact", entries[0].RuleID)
	require.Contains(t, entries[0].Detail, "aws-access-key")
}
