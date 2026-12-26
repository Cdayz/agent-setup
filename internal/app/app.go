// Package app wires the neutral building blocks into runnable commands.
package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/rs/zerolog"

	"github.com/cdayz/agents-setup/internal/audit"
	"github.com/cdayz/agents-setup/internal/harness"
	"github.com/cdayz/agents-setup/internal/rules"
	"github.com/cdayz/agents-setup/internal/statusline"
	"github.com/cdayz/agents-setup/internal/translate"
	"github.com/cdayz/agents-setup/internal/uiutil"
	"github.com/cdayz/agents-setup/internal/usage"
)

const stdinLimitBytes = 1 << 20

type Deps struct {
	Stdin  io.Reader
	Stdout io.Writer

	Log zerolog.Logger

	PreTool  harness.PreToolAdapter
	PostTool harness.PostToolAdapter
	Status   harness.StatusAdapter
	Rules    *rules.RuleSet

	Usage    usage.Provider
	Cache    usage.Cache
	CacheTTL time.Duration

	Audit      *audit.Logger
	AuditPath  string
	SecretScan SecretScanRunner

	Now      func() time.Time
	Width    int
	MaxLines int
	NoColor  bool
	ShowCost bool
	ShowGit  bool
	Home     string

	// TermWidth reports the terminal width the line should fit; nil or a
	// zero result disables adaptive degradation.
	TermWidth func() int

	// GitInfo reports the branch and dirty-entry count for a directory; ok
	// is false outside a git work tree.
	GitInfo func(dir string) (branch string, dirty int, ok bool)

	// LookPath is exec.LookPath; injectable for doctor tests.
	LookPath func(string) (string, error)

	// Token and TokenTrace expose the resolved quota token to doctor.
	Token      string
	TokenTrace []string
}

func (d Deps) RunStatusline(ctx context.Context) error {
	raw, _ := io.ReadAll(io.LimitReader(d.Stdin, stdinLimitBytes))
	info, err := d.Status.DecodeStatus(raw)
	if err != nil {
		info = harness.StatusInfo{}
	}
	if d.ShowGit && info.Dir != "" && d.GitInfo != nil {
		if branch, dirty, ok := d.GitInfo(info.Dir); ok {
			info.GitBranch = branch
			info.GitDirty = dirty
		}
	}
	now := d.now()
	u, embedded := embeddedUsage(d.Status, raw)
	err = nil
	if !embedded {
		u, err = usage.FetchWithCache(ctx, d.Usage, d.Cache, d.CacheTTL, now)
	}
	hint := statuslineEmptyHint(err, u)
	termWidth := 0
	if d.TermWidth != nil {
		termWidth = d.TermWidth()
	}
	fmt.Fprintln(d.Stdout, statusline.Render(info, u, statusline.Options{
		Width:     d.Width,
		TermWidth: termWidth,
		MaxLines:  d.MaxLines,
		Now:       now(),
		NoColor:   d.NoColor,
		EmptyHint: hint,
		Home:      d.Home,
		ShowCost:  d.ShowCost,
	}))
	return nil
}

func (d Deps) RunPreToolHook(_ context.Context) error {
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
		// A deny with a known safe translation becomes allow-with-rewrite:
		// the harness swaps in the rewritten command without a retry round-trip.
		if rule.TranslateTo != "" && decision.Kind == harness.DecisionDeny {
			if rewritten, ok := translate.For(rule.TranslateTo, call.Command); ok {
				decision = harness.Decision{
					Kind:           harness.DecisionAllow,
					Reason:         "rewritten: " + rewritten,
					RewriteCommand: rewritten,
				}
			}
		}
		auditDecision := string(decision.Kind)
		detail := firstNonEmpty(call.Command, call.FilePath)
		if decision.RewriteCommand != "" {
			// Rewrites get their own decision word: "allow" would hide the
			// fact that the model's command was replaced.
			auditDecision = "rewrite"
			detail = detail + " → " + decision.RewriteCommand
		}
		d.Audit.Record(audit.Entry{
			SessionID: call.SessionID,
			ToolName:  call.ToolName,
			Decision:  auditDecision,
			RuleID:    rule.ID,
			Detail:    detail,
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

func (d Deps) RunAuditShow(limit int) error {
	entries, err := audit.ReadAll(d.AuditPath)
	if err != nil {
		return fmt.Errorf("no audit log yet — decisions land in %s as the hook fires", d.AuditPath)
	}
	if len(entries) > limit {
		entries = entries[len(entries)-limit:]
	}
	for _, e := range entries {
		fmt.Fprintln(d.Stdout, auditLine(e, d.NoColor))
	}
	return nil
}

// auditLine renders one colored, column-aligned entry.
func auditLine(e audit.Entry, noColor bool) string {
	when := uiutil.Dim + e.Time.Format("01-02 15:04:05") + uiutil.Reset
	decision := fmt.Sprintf("%-6s", e.Decision)
	rule := fmt.Sprintf("%-24s", e.RuleID)
	tool := fmt.Sprintf("%-10s", e.ToolName)
	if !noColor {
		if color := uiutil.ColorForDecision(e.Decision); color != "" {
			decision = color + decision + uiutil.Reset
		}
		rule = uiutil.Bold + rule + uiutil.Reset
		detail := uiutil.Dim + e.Detail + uiutil.Reset
		return strings.TrimRight(fmt.Sprintf("%s %s %s %s %s", when, decision, rule, tool, detail), " ")
	}
	return strings.TrimRight(fmt.Sprintf("%s %s %s %s %s", when, decision, rule, tool, e.Detail), " ")
}

func (d Deps) RunAuditStats() error {
	entries, err := audit.ReadAll(d.AuditPath)
	if err != nil {
		return fmt.Errorf("no audit log yet — decisions land in %s as the hook fires", d.AuditPath)
	}
	counts := map[string]int{}
	total := 0
	for _, e := range entries {
		counts[e.RuleID+" "+e.Decision]++
		total++
	}
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		fmt.Fprintf(d.Stdout, "%s\t%d\n", k, counts[k])
	}
	fmt.Fprintf(d.Stdout, "total\t%d\n", total)
	return nil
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
