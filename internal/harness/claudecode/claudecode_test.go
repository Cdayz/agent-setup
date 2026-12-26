package claudecode_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/cdayz/agents-setup/internal/harness"
	"github.com/cdayz/agents-setup/internal/harness/claudecode"
)

func TestDecodePreToolCallExtractsCommand(t *testing.T) {
	raw := []byte(`{"session_id":"s1","tool_name":"Bash","tool_input":{"command":" grep -rn foo . "}}`)
	call, err := claudecode.PreTool{}.DecodePreToolCall(raw)
	require.NoError(t, err)
	require.Equal(t, "s1", call.SessionID)
	require.Equal(t, "Bash", call.ToolName)
	require.Equal(t, "grep -rn foo .", call.Command)
}

func TestDecodePreToolCallExtractsFilePath(t *testing.T) {
	raw := []byte(`{"tool_name":"Edit","tool_input":{"file_path":"/repo/.env.local"}}`)
	call, err := claudecode.PreTool{}.DecodePreToolCall(raw)
	require.NoError(t, err)
	require.Equal(t, "/repo/.env.local", call.FilePath)
}

func TestDecodePreToolCallRejectsGarbage(t *testing.T) {
	_, err := claudecode.PreTool{}.DecodePreToolCall([]byte("{not json"))
	require.Error(t, err)
}

func TestEncodePreToolDecisionDeny(t *testing.T) {
	raw := claudecode.PreTool{}.EncodePreToolDecision(harness.Decision{Kind: harness.DecisionDeny, Reason: "use rg"})
	var out map[string]any
	require.NoError(t, json.Unmarshal(raw, &out))
	specific := out["hookSpecificOutput"].(map[string]any)
	require.Equal(t, "PreToolUse", specific["hookEventName"])
	require.Equal(t, "deny", specific["permissionDecision"])
	require.Equal(t, "use rg", specific["permissionDecisionReason"])
	require.NotContains(t, specific, "additionalContext")
}

func TestEncodePreToolDecisionAdviseInjectsContext(t *testing.T) {
	raw := claudecode.PreTool{}.EncodePreToolDecision(harness.Decision{Kind: harness.DecisionAdvise, Reason: "try ast-grep"})
	var out map[string]any
	require.NoError(t, json.Unmarshal(raw, &out))
	specific := out["hookSpecificOutput"].(map[string]any)
	require.Equal(t, "allow", specific["permissionDecision"])
	require.Equal(t, "try ast-grep", specific["additionalContext"])
}

func TestEncodePreToolDecisionAllow(t *testing.T) {
	raw := claudecode.PreTool{}.EncodePreToolDecision(harness.Decision{Kind: harness.DecisionAllow})
	var out map[string]any
	require.NoError(t, json.Unmarshal(raw, &out))
	specific := out["hookSpecificOutput"].(map[string]any)
	require.Equal(t, "allow", specific["permissionDecision"])
	require.NotContains(t, specific, "updatedInput")
}

func TestEncodePreToolDecisionAllowWithRewrite(t *testing.T) {
	raw := claudecode.PreTool{}.EncodePreToolDecision(harness.Decision{
		Kind:           harness.DecisionAllow,
		Reason:         "rewritten: rg -n -- foo .",
		RewriteCommand: "rg -n -- foo .",
	})
	var out map[string]any
	require.NoError(t, json.Unmarshal(raw, &out))
	specific := out["hookSpecificOutput"].(map[string]any)
	require.Equal(t, "allow", specific["permissionDecision"])
	input := specific["updatedInput"].(map[string]any)
	require.Equal(t, "rg -n -- foo .", input["command"])
}

func TestDecodeStatusReadsEffortLevel(t *testing.T) {
	raw := []byte(`{"model":{"id":"glm-5","display_name":"GLM-5"},"effort":{"level":"high"}}`)
	info, err := claudecode.Status{}.DecodeStatus(raw)
	require.NoError(t, err)
	require.Equal(t, "GLM-5", info.Model)
	require.Equal(t, "high", info.Effort)
}

func TestDecodeStatusFallsBackToID(t *testing.T) {
	info, err := claudecode.Status{}.DecodeStatus([]byte(`{"model":{"id":"glm-5"}}`))
	require.NoError(t, err)
	require.Equal(t, "glm-5", info.Model)
	require.Empty(t, info.Effort)
}

func TestDecodeUsageWindowsFromRateLimits(t *testing.T) {
	raw := []byte(`{"rate_limits":{"five_hour":{"used_percentage":23.5,"resets_at":1738425600},"seven_day":{"used_percentage":41.2,"resets_at":1738857600}}}`)
	windows, ok := claudecode.Status{}.DecodeUsageWindows(raw)
	require.True(t, ok)
	require.Len(t, windows, 2)
	require.Equal(t, "5h", windows[0].Label)
	require.InDelta(t, 23.5, windows[0].UsedPercent, 1e-9)
	require.Equal(t, time.Unix(1738425600, 0), windows[0].ResetsAt)
	require.Equal(t, "week", windows[1].Label)
	require.InDelta(t, 41.2, windows[1].UsedPercent, 1e-9)
}

func TestDecodeUsageWindowsAbsentWithoutRateLimits(t *testing.T) {
	_, ok := claudecode.Status{}.DecodeUsageWindows([]byte(`{"model":{"display_name":"GLM-5"}}`))
	require.False(t, ok)
}

func TestDecodeStatusPrefersComputedContextPercent(t *testing.T) {
	raw := []byte(`{"model":{"display_name":"GLM-5"},"context_window":{"used_percentage":0,"total_input_tokens":180000,"context_window_size":1000000}}`)
	info, err := claudecode.Status{}.DecodeStatus(raw)
	require.NoError(t, err)
	require.NotNil(t, info.ContextPercent)
	require.InDelta(t, 18, *info.ContextPercent, 1e-9, "computed from cumulative tokens, not the compact-window percentage")
}

func TestDecodeStatusFallsBackToUsedPercentage(t *testing.T) {
	raw := []byte(`{"context_window":{"used_percentage":43}}`)
	info, err := claudecode.Status{}.DecodeStatus(raw)
	require.NoError(t, err)
	require.NotNil(t, info.ContextPercent)
	require.InDelta(t, 43, *info.ContextPercent, 1e-9)
}
