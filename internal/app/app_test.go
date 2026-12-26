package app_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"github.com/cdayz/agents-setup/internal/app"
	"github.com/cdayz/agents-setup/internal/audit"
	"github.com/cdayz/agents-setup/internal/harness/claudecode"
	"github.com/cdayz/agents-setup/internal/rules"
	"github.com/cdayz/agents-setup/internal/usage"
)

type fixedUsage struct {
	u   usage.Usage
	err error
}

func (f fixedUsage) FetchUsage(context.Context) (usage.Usage, error) {
	return f.u, f.err
}

func testDeps(t *testing.T, stdin string, provider usage.Provider) (app.Deps, *bytes.Buffer) {
	t.Helper()
	ruleSet, _, err := rules.Load(rules.Options{IncludeDefaults: true, DisableOnce: true})
	require.NoError(t, err)
	var stdout bytes.Buffer
	return app.Deps{
		Stdin:    strings.NewReader(stdin),
		Stdout:   &stdout,
		Log:      zerolog.Nop(),
		PreTool:  claudecode.PreTool{},
		PostTool: claudecode.PreTool{},
		Status:   claudecode.Status{},
		Rules:    ruleSet,
		Usage:    provider,
		Cache:    usage.Cache{Path: filepath.Join(t.TempDir(), "usage.json")},
		CacheTTL: time.Minute,
		Audit:    audit.Disabled(),
		Now:      func() time.Time { return time.UnixMilli(1798500000000) },
		Width:    10,
		NoColor:  true,
	}, &stdout
}

func TestRunPreToolHookRewritesGrepToRipgrep(t *testing.T) {
	deps, stdout := testDeps(t, `{"session_id":"s1","tool_name":"Bash","tool_input":{"command":"grep -n foo ."}}`, fixedUsage{})
	deps.AuditPath = filepath.Join(t.TempDir(), "audit.jsonl")
	deps.Audit = audit.New(deps.AuditPath)
	require.NoError(t, deps.RunPreToolHook(context.Background()))
	require.Contains(t, stdout.String(), `"permissionDecision":"allow"`)
	require.Contains(t, stdout.String(), `"updatedInput":{"command":"rg -n -- foo ."}`)

	entries, err := audit.ReadAll(deps.AuditPath)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.Equal(t, "rewrite", entries[0].Decision, "successful rewrites are recorded as rewrite, not allow")
	require.Contains(t, entries[0].Detail, "grep -n foo . → rg -n -- foo .")
}

func TestRunPreToolHookDeniesUntranslatableGrep(t *testing.T) {
	deps, stdout := testDeps(t, `{"session_id":"s1","tool_name":"Bash","tool_input":{"command":"grep -P '\\d+' ."}}`, fixedUsage{})
	require.NoError(t, deps.RunPreToolHook(context.Background()))
	require.Contains(t, stdout.String(), `"permissionDecision":"deny"`)
	require.Contains(t, stdout.String(), "rg")
}

func TestRunPreToolHookAllowsUnmatchedCall(t *testing.T) {
	deps, stdout := testDeps(t, `{"tool_name":"Bash","tool_input":{"command":"rg -n foo ."}}`, fixedUsage{})
	require.NoError(t, deps.RunPreToolHook(context.Background()))
	require.Contains(t, stdout.String(), `"permissionDecision":"allow"`)
}

func TestRunPreToolHookFailsOpenOnGarbageInput(t *testing.T) {
	deps, stdout := testDeps(t, `{broken`, fixedUsage{})
	require.NoError(t, deps.RunPreToolHook(context.Background()))
	require.Contains(t, stdout.String(), `"permissionDecision":"allow"`)
}

func TestRunStatuslineRendersModelAndUsage(t *testing.T) {
	provider := fixedUsage{u: usage.Usage{Windows: []usage.Window{
		{Label: "5h", UsedPercent: 41.6, ResetsAt: time.UnixMilli(1798500000000).Add(2 * time.Hour)},
		{Label: "week", UsedPercent: 12, ResetsAt: time.UnixMilli(1798500000000).Add(6 * 24 * time.Hour)},
	}}}
	deps, stdout := testDeps(t, `{"model":{"display_name":"GLM-5"}}`, provider)
	require.NoError(t, deps.RunStatusline(context.Background()))
	require.Contains(t, stdout.String(), "GLM-5 | 5h")
	require.Contains(t, stdout.String(), "42% resets 2h0m")
}

func TestRunStatuslineSurvivesProviderFailure(t *testing.T) {
	deps, stdout := testDeps(t, `{"model":{"display_name":"GLM-5"}}`, fixedUsage{err: context.DeadlineExceeded})
	require.NoError(t, deps.RunStatusline(context.Background()))
	require.Contains(t, stdout.String(), "GLM-5")
	require.Contains(t, stdout.String(), "agentctl quota refresh")
}

func TestRunStatuslineReportsMissingToken(t *testing.T) {
	deps, stdout := testDeps(t, `{}`, fixedUsage{err: usage.ErrNoToken})
	require.NoError(t, deps.RunStatusline(context.Background()))
	require.Contains(t, stdout.String(), "no token")
}

func TestRunQuotaRefreshWritesCacheAndPrintsWindows(t *testing.T) {
	provider := fixedUsage{u: usage.Usage{Windows: []usage.Window{
		{Label: "5h", UsedPercent: 41.6, ResetsAt: time.UnixMilli(1798500000000)},
	}}}
	deps, stdout := testDeps(t, "", provider)
	require.NoError(t, deps.RunQuotaRefresh(context.Background()))
	require.Contains(t, stdout.String(), "5h\t41.6%")

	cached, _, err := deps.Cache.Read()
	require.NoError(t, err)
	require.Len(t, cached.Windows, 1)
}

func TestRunQuotaShowWithoutCacheErrors(t *testing.T) {
	deps, _ := testDeps(t, "", fixedUsage{})
	require.ErrorContains(t, deps.RunQuotaShow(), "agentctl quota refresh")
}

func TestRunAuditShowAndStats(t *testing.T) {
	deps, stdout := testDeps(t, "", fixedUsage{})
	deps.AuditPath = filepath.Join(t.TempDir(), "audit.jsonl")
	logger := audit.New(deps.AuditPath)
	logger.Record(audit.Entry{ToolName: "Bash", Decision: "deny", RuleID: "prefer-rg", Detail: "grep x"})
	logger.Record(audit.Entry{ToolName: "Write", Decision: "advise", RuleID: "env-file-write", Detail: ".env"})

	deps.NoColor = true
	require.NoError(t, deps.RunAuditShow(20))
	require.Contains(t, stdout.String(), "deny   prefer-rg                Bash       grep x")
	require.Contains(t, stdout.String(), "advise env-file-write           Write      .env")

	require.NoError(t, deps.RunAuditStats())
	require.Contains(t, stdout.String(), "prefer-rg deny\t1")
	require.Contains(t, stdout.String(), "total\t2")
}

func TestRunAuditShowColorizesDecisions(t *testing.T) {
	deps, stdout := testDeps(t, "", fixedUsage{})
	deps.NoColor = false
	deps.AuditPath = filepath.Join(t.TempDir(), "audit.jsonl")
	logger := audit.New(deps.AuditPath)
	logger.Record(audit.Entry{ToolName: "Bash", Decision: "deny", RuleID: "prefer-rg", Detail: "grep x"})

	require.NoError(t, deps.RunAuditShow(20))
	require.Contains(t, stdout.String(), "\033[1;31m", "deny rows are bold red")
	require.Contains(t, stdout.String(), "\033[2m", "timestamps are dim")
}

func TestRunAuditShowWithoutLogErrors(t *testing.T) {
	deps, _ := testDeps(t, "", fixedUsage{})
	deps.AuditPath = filepath.Join(t.TempDir(), "missing.jsonl")
	require.ErrorContains(t, deps.RunAuditShow(20), "no audit log yet")
}

func TestRunSecretGuardFlagsLeak(t *testing.T) {
	path := filepath.Join(t.TempDir(), "leaked.txt")
	require.NoError(t, os.WriteFile(path, []byte("token = leaked-value\n"), 0o600))
	deps, _ := testDeps(t, `{"session_id":"s","tool_name":"Write","tool_input":{"file_path":"`+path+`"}}`, fixedUsage{})
	deps.SecretScan = func(context.Context, []byte) (string, bool, error) { return "aws-access-key: line 1\n", true, nil }

	err := deps.RunSecretGuard(context.Background())
	require.ErrorIs(t, err, app.ErrSecretsFound)
	require.Contains(t, err.Error(), path)
}

func TestRunSecretGuardSkipsTestArtifacts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "scan_test.go")
	require.NoError(t, os.WriteFile(path, []byte("whatever"), 0o600))
	deps, _ := testDeps(t, `{"session_id":"s","tool_name":"Write","tool_input":{"file_path":"`+path+`"}}`, fixedUsage{})
	calls := 0
	deps.SecretScan = func(context.Context, []byte) (string, bool, error) { calls++; return "", false, nil }

	require.NoError(t, deps.RunSecretGuard(context.Background()))
	require.Zero(t, calls, "test artifacts must not be scanned")
}

func TestRunSecretGuardPassesCleanFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "clean.txt")
	require.NoError(t, os.WriteFile(path, []byte("hello\n"), 0o600))
	deps, _ := testDeps(t, `{"session_id":"s","tool_name":"Write","tool_input":{"file_path":"`+path+`"}}`, fixedUsage{})
	calls := 0
	deps.SecretScan = func(context.Context, []byte) (string, bool, error) { calls++; return "", false, nil }

	require.NoError(t, deps.RunSecretGuard(context.Background()))
	require.Equal(t, 1, calls)
}

func TestRunSecretGuardSkipsNonFileTools(t *testing.T) {
	deps, _ := testDeps(t, `{"session_id":"s","tool_name":"Bash","tool_input":{"command":"ls"}}`, fixedUsage{})
	calls := 0
	deps.SecretScan = func(context.Context, []byte) (string, bool, error) { calls++; return "", false, nil }

	require.NoError(t, deps.RunSecretGuard(context.Background()))
	require.Zero(t, calls)
}

func TestRunSecretGuardSurvivesScannerFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.txt")
	require.NoError(t, os.WriteFile(path, []byte("x"), 0o600))
	deps, _ := testDeps(t, `{"session_id":"s","tool_name":"Write","tool_input":{"file_path":"`+path+`"}}`, fixedUsage{})
	deps.SecretScan = func(context.Context, []byte) (string, bool, error) {
		return "", false, errors.New("gitleaks: unknown command")
	}

	require.NoError(t, deps.RunSecretGuard(context.Background()))
}
