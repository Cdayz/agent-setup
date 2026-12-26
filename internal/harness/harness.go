// Package harness defines harness-neutral contracts for agent tool calls,
// decisions, and status payloads. Concrete wire formats live in subpackages.
package harness

import (
	"encoding/json"

	"github.com/cdayz/agents-setup/internal/usage"
)

// ToolCall is one pre-execution tool invocation, stripped of wire details.
type ToolCall struct {
	SessionID string
	ToolName  string
	Command   string // shell-style tools
	FilePath  string // file-style tools
}

type DecisionKind string

const (
	DecisionAllow  DecisionKind = "allow"
	DecisionAdvise DecisionKind = "advise"
	DecisionDeny   DecisionKind = "deny"
)

// Decision is the policy verdict for a ToolCall. Reason is the block message
// for Deny and the injected context for Advise. RewriteCommand, when set with
// Allow, asks the adapter to replace the invocation with the rewritten one
// via the harness's input-update mechanism.
type Decision struct {
	Kind           DecisionKind
	Reason         string
	RewriteCommand string
}

// StatusInfo is what a status line needs to know about the running session.
type StatusInfo struct {
	Model          string
	Effort         string
	Dir            string
	GitBranch      string
	GitDirty       int
	ContextPercent *float64
	CostUSD        *float64
}

// PreToolAdapter converts between a harness's pre-tool-call wire format and
// neutral types.
type PreToolAdapter interface {
	DecodePreToolCall(raw []byte) (ToolCall, error)
	EncodePreToolDecision(d Decision) []byte
}

// PostToolAdapter decodes a harness's post-tool-call payload, exposing the
// raw tool response so a rewrite can stay shape-preserving.
type PostToolAdapter interface {
	DecodePostToolCall(raw []byte) (call ToolCall, response json.RawMessage, err error)
}

// StatusAdapter decodes a harness's statusline stdin payload.
type StatusAdapter interface {
	DecodeStatus(raw []byte) (StatusInfo, error)
}

// EmbeddedUsage is an optional StatusAdapter extension for payloads that
// carry usage windows directly, making a subscription provider redundant.
type EmbeddedUsage interface {
	DecodeUsageWindows(raw []byte) ([]usage.Window, bool)
}
