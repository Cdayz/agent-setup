package app_test

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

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

func testDeps(t *testing.T, stdin string, provider usage.Provider) (app.Deps, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	ruleSet, err := rules.Load(rules.Options{IncludeDefaults: true, DisableOnce: true})
	require.NoError(t, err)
	var stdout, stderr bytes.Buffer
	return app.Deps{
		Stdin:    strings.NewReader(stdin),
		Stdout:   &stdout,
		Stderr:   &stderr,
		PreTool:  claudecode.PreTool{},
		Status:   claudecode.Status{},
		Rules:    ruleSet,
		Usage:    provider,
		Cache:    usage.Cache{Path: filepath.Join(t.TempDir(), "usage.json")},
		CacheTTL: time.Minute,
		Audit:    audit.Disabled(),
		Now:      func() time.Time { return time.UnixMilli(1798500000000) },
		Width:    10,
		NoColor:  true,
	}, &stdout, &stderr
}

func TestRunPreToolHookDeniesGrepWithHint(t *testing.T) {
	deps, stdout, _ := testDeps(t, `{"session_id":"s1","tool_name":"Bash","tool_input":{"command":"grep -n foo ."}}`, fixedUsage{})
	require.NoError(t, deps.RunPreToolHook(context.Background()))
	require.Contains(t, stdout.String(), `"permissionDecision":"deny"`)
	require.Contains(t, stdout.String(), "use `rg`")
}

func TestRunPreToolHookAllowsUnmatchedCall(t *testing.T) {
	deps, stdout, _ := testDeps(t, `{"tool_name":"Bash","tool_input":{"command":"rg -n foo ."}}`, fixedUsage{})
	require.NoError(t, deps.RunPreToolHook(context.Background()))
	require.Contains(t, stdout.String(), `"permissionDecision":"allow"`)
}

func TestRunPreToolHookFailsOpenOnGarbageInput(t *testing.T) {
	deps, stdout, stderr := testDeps(t, `{broken`, fixedUsage{})
	require.NoError(t, deps.RunPreToolHook(context.Background()))
	require.Contains(t, stdout.String(), `"permissionDecision":"allow"`)
	require.NotEmpty(t, stderr.String())
}

func TestRunStatuslineRendersModelAndUsage(t *testing.T) {
	provider := fixedUsage{u: usage.Usage{Windows: []usage.Window{
		{Label: "5h", UsedPercent: 41.6, ResetsAt: time.UnixMilli(1798500000000).Add(2 * time.Hour)},
		{Label: "week", UsedPercent: 12, ResetsAt: time.UnixMilli(1798500000000).Add(6 * 24 * time.Hour)},
	}}}
	deps, stdout, _ := testDeps(t, `{"model":{"display_name":"GLM-5"}}`, provider)
	require.NoError(t, deps.RunStatusline(context.Background()))
	require.Contains(t, stdout.String(), "GLM-5 | 5h")
	require.Contains(t, stdout.String(), "42% resets 2h0m")
}

func TestRunStatuslineSurvivesProviderFailure(t *testing.T) {
	deps, stdout, _ := testDeps(t, `{"model":{"display_name":"GLM-5"}}`, fixedUsage{err: context.DeadlineExceeded})
	require.NoError(t, deps.RunStatusline(context.Background()))
	require.Contains(t, stdout.String(), "GLM-5")
	require.Contains(t, stdout.String(), "agentctl quota refresh")
}

func TestRunStatuslineReportsMissingToken(t *testing.T) {
	deps, stdout, _ := testDeps(t, `{}`, fixedUsage{err: usage.ErrNoToken})
	require.NoError(t, deps.RunStatusline(context.Background()))
	require.Contains(t, stdout.String(), "no token")
}

func TestRunQuotaRefreshWritesCacheAndPrintsWindows(t *testing.T) {
	provider := fixedUsage{u: usage.Usage{Windows: []usage.Window{
		{Label: "5h", UsedPercent: 41.6, ResetsAt: time.UnixMilli(1798500000000)},
	}}}
	deps, stdout, _ := testDeps(t, "", provider)
	require.NoError(t, deps.RunQuotaRefresh(context.Background()))
	require.Contains(t, stdout.String(), "5h\t41.6%")

	cached, _, err := deps.Cache.Read()
	require.NoError(t, err)
	require.Len(t, cached.Windows, 1)
}

func TestRunQuotaShowWithoutCacheErrors(t *testing.T) {
	deps, _, _ := testDeps(t, "", fixedUsage{})
	require.ErrorContains(t, deps.RunQuotaShow(), "agentctl quota refresh")
}
