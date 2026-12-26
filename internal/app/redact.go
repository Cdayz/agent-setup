package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/cdayz/agents-setup/internal/audit"
	"github.com/cdayz/agents-setup/internal/secretscan"
)

// RunRedact reads a PostToolUse payload, masks secrets inside the tool
// response and emits hookSpecificOutput.updatedToolOutput. The response is
// rewritten as raw JSON — only string contents are replaced, so any tool's
// output shape survives. A clean or non-JSON response is a silent no-op.
func (d Deps) RunRedact(_ context.Context) error {
	raw, _ := io.ReadAll(io.LimitReader(d.Stdin, stdinLimitBytes))
	call, responseRaw, err := d.PostTool.DecodePostToolCall(raw)
	if err != nil || len(responseRaw) == 0 {
		return nil //nolint:nilerr // unparsable input — pass the original output through
	}

	var compact bytes.Buffer
	if err := json.Compact(&compact, responseRaw); err != nil {
		return nil //nolint:nilerr // not JSON — nothing can be masked safely
	}
	masked, matches := secretscan.Redact(compact.Bytes())
	if len(matches) == 0 {
		return nil
	}

	var updated json.RawMessage
	if err := json.Unmarshal([]byte(masked), &updated); err != nil {
		return nil //nolint:nilerr // never emit broken JSON — the original is the safer default
	}

	rules := map[string]int{}
	for _, m := range matches {
		rules[m.Rule]++
	}
	names := make([]string, 0, len(rules))
	for r := range rules {
		names = append(names, fmt.Sprintf("%s x%d", r, rules[r]))
	}
	sort.Strings(names)
	summary := strings.Join(names, ", ")

	payload := struct {
		HookSpecificOutput struct {
			HookEventName     string          `json:"hookEventName"`
			UpdatedToolOutput json.RawMessage `json:"updatedToolOutput"`
			AdditionalContext string          `json:"additionalContext,omitempty"`
		} `json:"hookSpecificOutput"`
	}{}
	payload.HookSpecificOutput.HookEventName = "PostToolUse"
	payload.HookSpecificOutput.UpdatedToolOutput = updated
	payload.HookSpecificOutput.AdditionalContext = fmt.Sprintf("agentctl: masked %d secret(s) in tool output (%s)", len(matches), summary)

	encoded, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("encode redact payload: %w", err)
	}
	d.Audit.Record(audit.Entry{
		SessionID: call.SessionID,
		ToolName:  call.ToolName,
		Decision:  "redact",
		RuleID:    "secret-redact",
		Detail:    summary,
	})
	d.emit(encoded)
	return nil
}
