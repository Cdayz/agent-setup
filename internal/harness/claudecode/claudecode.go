// Package claudecode adapts the Claude Code wire formats: the PreToolUse hook
// payload and the statusline stdin JSON.
package claudecode

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/cdayz/agents-setup/internal/harness"
	"github.com/cdayz/agents-setup/internal/usage"
)

// PreTool implements harness.PreToolAdapter for Claude Code hooks.
type PreTool struct{}

// Status implements harness.StatusAdapter for the Claude Code statusline.
type Status struct{}

type preToolInput struct {
	SessionID string          `json:"session_id"`
	ToolName  string          `json:"tool_name"`
	ToolInput json.RawMessage `json:"tool_input"`
}

func (PreTool) DecodePreToolCall(raw []byte) (harness.ToolCall, error) {
	var in preToolInput
	if err := json.Unmarshal(raw, &in); err != nil {
		return harness.ToolCall{}, fmt.Errorf("claudecode: decode hook input: %w", err)
	}
	call := harness.ToolCall{SessionID: in.SessionID, ToolName: in.ToolName}
	switch in.ToolName {
	case "Bash":
		var toolInput struct {
			Command string `json:"command"`
		}
		_ = json.Unmarshal(in.ToolInput, &toolInput)
		call.Command = strings.TrimSpace(toolInput.Command)
	case "Write", "Edit", "MultiEdit", "NotebookEdit":
		var toolInput struct {
			FilePath string `json:"file_path"`
		}
		_ = json.Unmarshal(in.ToolInput, &toolInput)
		call.FilePath = toolInput.FilePath
	}
	return call, nil
}

type hookSpecificOutput struct {
	HookEventName            string        `json:"hookEventName"`
	PermissionDecision       string        `json:"permissionDecision,omitempty"`
	PermissionDecisionReason string        `json:"permissionDecisionReason,omitempty"`
	AdditionalContext        string        `json:"additionalContext,omitempty"`
	UpdatedInput             *updatedInput `json:"updatedInput,omitempty"`
}

// updatedInput replaces the entire tool_input; only shell commands are
// rewritten, so only the command field is carried.
type updatedInput struct {
	Command string `json:"command"`
}

func (PreTool) EncodePreToolDecision(d harness.Decision) []byte {
	out := struct {
		HookSpecificOutput hookSpecificOutput `json:"hookSpecificOutput"`
	}{HookSpecificOutput: hookSpecificOutput{HookEventName: "PreToolUse"}}
	switch d.Kind {
	case harness.DecisionDeny:
		out.HookSpecificOutput.PermissionDecision = "deny"
		out.HookSpecificOutput.PermissionDecisionReason = d.Reason
	case harness.DecisionAdvise:
		out.HookSpecificOutput.PermissionDecision = "allow"
		out.HookSpecificOutput.AdditionalContext = d.Reason
	default:
		out.HookSpecificOutput.PermissionDecision = "allow"
		if d.RewriteCommand != "" {
			out.HookSpecificOutput.UpdatedInput = &updatedInput{Command: d.RewriteCommand}
		}
	}
	raw, _ := json.Marshal(out)
	return raw
}

type postToolInput struct {
	SessionID    string          `json:"session_id"`
	ToolName     string          `json:"tool_name"`
	ToolResponse json.RawMessage `json:"tool_response"`
}

// DecodePostToolCall parses the PostToolUse payload and returns the tool
// response verbatim — rewrites keep its structure and only replace string
// contents, so any tool's output shape survives.
func (PreTool) DecodePostToolCall(raw []byte) (call harness.ToolCall, response json.RawMessage, err error) {
	var in postToolInput
	if err := json.Unmarshal(raw, &in); err != nil {
		return harness.ToolCall{}, nil, fmt.Errorf("claudecode: decode post-tool input: %w", err)
	}
	call = harness.ToolCall{SessionID: in.SessionID, ToolName: in.ToolName}
	response = in.ToolResponse
	return call, response, nil
}

type statusInput struct {
	Model struct {
		ID          string `json:"id"`
		DisplayName string `json:"display_name"`
	} `json:"model"`
	Effort struct {
		Level string `json:"level"`
	} `json:"effort"`
	Workspace struct {
		CurrentDir string `json:"current_dir"`
	} `json:"workspace"`
	ContextWindow struct {
		UsedPercentage    *float64 `json:"used_percentage"`
		TotalInputTokens  *int64   `json:"total_input_tokens"`
		ContextWindowSize *int     `json:"context_window_size"`
	} `json:"context_window"`
	Cost struct {
		TotalCostUSD *float64 `json:"total_cost_usd"`
	} `json:"cost"`
	RateLimits *rateLimits `json:"rate_limits"`
}

type rateLimits struct {
	FiveHour *rateWindow `json:"five_hour"`
	SevenDay *rateWindow `json:"seven_day"`
}

type rateWindow struct {
	UsedPercentage *float64 `json:"used_percentage"`
	ResetsAt       *int64   `json:"resets_at"`
}

func (Status) DecodeStatus(raw []byte) (harness.StatusInfo, error) {
	var in statusInput
	if err := json.Unmarshal(raw, &in); err != nil {
		return harness.StatusInfo{}, fmt.Errorf("claudecode: decode status input: %w", err)
	}
	model := in.Model.DisplayName
	if model == "" {
		model = in.Model.ID
	}
	info := harness.StatusInfo{Model: model, Effort: in.Effort.Level, Dir: in.Workspace.CurrentDir}
	info.ContextPercent = stableContextPercent(in.ContextWindow.UsedPercentage, in.ContextWindow.TotalInputTokens, in.ContextWindow.ContextWindowSize)
	info.CostUSD = in.Cost.TotalCostUSD
	return info, nil
}

// stableContextPercent prefers full-window usage computed from cumulative
// tokens: used_percentage tracks the auto-compact window and resets to 0
// after each compaction, which makes the segment jump.
func stableContextPercent(usedPercentage *float64, totalTokens *int64, windowSize *int) *float64 {
	if totalTokens != nil && windowSize != nil && *windowSize > 0 {
		pct := float64(*totalTokens) / float64(*windowSize) * 100
		return &pct
	}
	return usedPercentage
}

// DecodeUsageWindows returns harness-reported usage windows (claude.ai
// subscriber sessions) when the payload carries rate_limits. resets_at is
// epoch seconds in this payload, unlike the z.ai provider which uses
// milliseconds.
func (Status) DecodeUsageWindows(raw []byte) ([]usage.Window, bool) {
	var in statusInput
	if err := json.Unmarshal(raw, &in); err != nil || in.RateLimits == nil {
		return nil, false
	}
	var windows []usage.Window
	if w := toWindow("5h", in.RateLimits.FiveHour); w != nil {
		windows = append(windows, *w)
	}
	if w := toWindow("week", in.RateLimits.SevenDay); w != nil {
		windows = append(windows, *w)
	}
	if len(windows) == 0 {
		return nil, false
	}
	return windows, true
}

func toWindow(label string, w *rateWindow) *usage.Window {
	if w == nil {
		return nil
	}
	out := usage.Window{Label: label}
	if w.UsedPercentage != nil {
		out.UsedPercent = *w.UsedPercentage
	}
	if w.ResetsAt != nil {
		out.ResetsAt = time.Unix(*w.ResetsAt, 0)
	}
	return &out
}
