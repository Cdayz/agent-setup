// Package app wires the neutral building blocks into runnable commands.
package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/rs/zerolog"

	"github.com/cdayz/agents-setup/internal/audit"
	"github.com/cdayz/agents-setup/internal/harness"
	"github.com/cdayz/agents-setup/internal/rules"
	"github.com/cdayz/agents-setup/internal/statusline"
	"github.com/cdayz/agents-setup/internal/uiutil"
	"github.com/cdayz/agents-setup/internal/usage"
)

const stdinLimitBytes = 1 << 20

type Deps struct {
	Stdin  io.Reader
	Stdout io.Writer

	Log zerolog.Logger

	PreTool harness.PreToolAdapter
	Status  harness.StatusAdapter
	Rules   *rules.RuleSet

	Usage    usage.Provider
	Cache    usage.Cache
	CacheTTL time.Duration

	Audit   *audit.Logger
	Now     func() time.Time
	Width   int
	NoColor bool
}

func (d Deps) RunStatusline(ctx context.Context) error {
	raw, _ := io.ReadAll(io.LimitReader(d.Stdin, stdinLimitBytes))
	info, err := d.Status.DecodeStatus(raw)
	if err != nil {
		info = harness.StatusInfo{}
	}
	now := d.now()
	u, embedded := embeddedUsage(d.Status, raw)
	err = nil
	if !embedded {
		u, err = usage.FetchWithCache(ctx, d.Usage, d.Cache, d.CacheTTL, now)
	}
	hint := statuslineEmptyHint(err, u)
	fmt.Fprintln(d.Stdout, statusline.Render(info, u, statusline.Options{
		Width:     d.Width,
		Now:       now(),
		NoColor:   d.NoColor,
		EmptyHint: hint,
	}))
	return nil
}

func (d Deps) RunPreToolHook(ctx context.Context) error {
	raw, _ := io.ReadAll(io.LimitReader(d.Stdin, stdinLimitBytes))
	call, err := d.PreTool.DecodePreToolCall(raw)
	if err != nil {
		// Fail open: a broken payload must not wedge the agent.
		d.Log.Warn().Err(err).Msg("hook input decode failed; allowing")
		d.emit(d.PreTool.EncodePreToolDecision(harness.Decision{Kind: harness.DecisionAllow}))
		return nil
	}

	rule, matched := d.Rules.Evaluate(rules.Input{
		SessionID: call.SessionID,
		ToolName:  call.ToolName,
		Command:   call.Command,
		FilePath:  call.FilePath,
	})

	decision := harness.Decision{Kind: harness.DecisionAllow}
	if matched {
		switch rule.Decision {
		case rules.DecisionDeny:
			decision = harness.Decision{Kind: harness.DecisionDeny, Reason: rule.Reason}
		case rules.DecisionAdvise:
			decision = harness.Decision{Kind: harness.DecisionAdvise, Reason: rule.Reason}
		}
		d.Audit.Record(audit.Entry{
			SessionID: call.SessionID,
			ToolName:  call.ToolName,
			Decision:  string(decision.Kind),
			RuleID:    rule.ID,
			Detail:    firstNonEmpty(call.Command, call.FilePath),
		})
	}
	d.emit(d.PreTool.EncodePreToolDecision(decision))
	return nil
}

func (d Deps) RunQuotaRefresh(ctx context.Context) error {
	u, err := d.Usage.FetchUsage(ctx)
	if err != nil {
		return err
	}
	if err := d.Cache.Write(u); err != nil {
		return fmt.Errorf("write cache: %w", err)
	}
	d.printWindows(u)
	return nil
}

func (d Deps) RunQuotaShow() error {
	u, _, err := d.Cache.Read()
	if err != nil {
		return fmt.Errorf("no cached usage — run: agentctl quota refresh")
	}
	d.printWindows(u)
	return nil
}

func (d Deps) printWindows(u usage.Usage) {
	now := d.now()()
	for _, w := range u.Windows {
		fmt.Fprintf(d.Stdout, "%s\t%.1f%%\tresets %s\n", w.Label, w.UsedPercent, uiutil.HumanizeRemaining(w.ResetsAt, now))
	}
}

func (d Deps) emit(payload []byte) {
	fmt.Fprintln(d.Stdout, string(payload))
}

func (d Deps) now() func() time.Time {
	if d.Now != nil {
		return d.Now
	}
	return time.Now
}

func statuslineEmptyHint(err error, u usage.Usage) string {
	switch {
	case errors.Is(err, usage.ErrNoToken):
		return "no token — set quota.token_keychain/token_command/token_file, or run: agentctl token set"
	case err != nil:
		return "usage unavailable — run: agentctl quota refresh"
	case len(u.Windows) == 0:
		return "usage: run agentctl quota refresh"
	default:
		return ""
	}
}

// embeddedUsage returns usage windows carried by the harness payload itself
// (claude.ai subscriber sessions), avoiding the subscription provider.
func embeddedUsage(s harness.StatusAdapter, raw []byte) (usage.Usage, bool) {
	embedded, ok := s.(harness.EmbeddedUsage)
	if !ok {
		return usage.Usage{}, false
	}
	windows, ok := embedded.DecodeUsageWindows(raw)
	if !ok || len(windows) == 0 {
		return usage.Usage{}, false
	}
	return usage.Usage{Windows: windows}, true
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
