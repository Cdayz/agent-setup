package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/rs/zerolog"
	"github.com/spf13/cobra"

	"github.com/cdayz/agents-setup/home"
	"github.com/cdayz/agents-setup/internal/app"
	"github.com/cdayz/agents-setup/internal/audit"
	"github.com/cdayz/agents-setup/internal/config"
	"github.com/cdayz/agents-setup/internal/harness/claudecode"
	"github.com/cdayz/agents-setup/internal/install"
	"github.com/cdayz/agents-setup/internal/logging"
	"github.com/cdayz/agents-setup/internal/rules"
	"github.com/cdayz/agents-setup/internal/secretscan"
	"github.com/cdayz/agents-setup/internal/secretstore"
	"github.com/cdayz/agents-setup/internal/setup"
	"github.com/cdayz/agents-setup/internal/statusline"
	"github.com/cdayz/agents-setup/internal/translate"
	"github.com/cdayz/agents-setup/internal/usage"
	"github.com/cdayz/agents-setup/internal/usage/zai"
)

const version = "0.3.0"

func main() {
	log := logging.New(os.Stderr)
	root := newRootCmd(log)
	if err := root.ExecuteContext(context.Background()); err != nil {
		log.Error().Err(err).Msg("agentctl failed")
		os.Exit(1)
	}
}

func newRootCmd(log zerolog.Logger) *cobra.Command {
	root := &cobra.Command{
		Use:           "agentctl",
		Short:         "agent harness guardrails, status line, and subscription usage",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	root.AddCommand(
		newStatuslineCmd(log),
		newHookCmd(log),
		newQuotaCmd(log),
		newTokenCmd(log),
		newRulesCmd(log),
		newAuditCmd(log),
		newGuardCmd(log),
		newInstallCmd(log),
		newSetupCmd(log),
		newDoctorCmd(log),
	)
	return root
}

type depsOptions struct {
	noColor  bool
	width    int
	maxLines int
	showCost bool
	showGit  bool
}

func buildDeps(log zerolog.Logger, opts depsOptions) (app.Deps, error) {
	cfg, cfgWarnings, _ := config.Load(config.Paths())
	for _, w := range cfgWarnings {
		log.Warn().Msg("config: " + w)
	}

	ruleSet, ruleWarnings, err := rules.Load(rules.Options{
		IncludeDefaults: cfg.Defaults == nil || *cfg.Defaults,
		Overrides:       cfg.Rules,
	})
	for _, w := range ruleWarnings {
		log.Warn().Msg("rules: " + w)
	}
	if err != nil {
		return app.Deps{}, fmt.Errorf("load rules: %w", err)
	}

	deps := app.Deps{
		Stdin:    os.Stdin,
		Stdout:   os.Stdout,
		Log:      log,
		PreTool:  claudecode.PreTool{},
		PostTool: claudecode.PreTool{},
		Status:   claudecode.Status{},
		Rules:    ruleSet,
		CacheTTL: time.Minute,
		Now:      time.Now,
		Width:    opts.width,
		MaxLines: opts.maxLines,
		NoColor:  opts.noColor,
		ShowCost: opts.showCost,
		ShowGit:  opts.showGit,
		Home:     userHome(),
		GitInfo:  gitInfo,
		LookPath: exec.LookPath,
		Audit:    audit.Disabled(),
	}

	if cfg.Audit == nil || *cfg.Audit {
		if path, err := audit.DefaultPath(); err == nil {
			deps.Audit = audit.New(path)
		}
	}
	if path, err := audit.DefaultPath(); err == nil {
		deps.AuditPath = path
	}
	if _, err := exec.LookPath("gitleaks"); err == nil {
		deps.SecretScan = app.RunGitleaks
	} else {
		log.Debug().Msg("gitleaks not installed — guard secrets uses the built-in basic scanner")
		deps.SecretScan = builtinSecretScan
	}

	quotaCfg := config.Quota{}
	if cfg.Quota != nil {
		quotaCfg = *cfg.Quota
	}
	cachePath := quotaCfg.CachePath
	if cachePath == "" {
		if cachePath, err = usage.DefaultCachePath(); err != nil {
			return app.Deps{}, err
		}
	}
	deps.Cache = usage.Cache{Path: cachePath}

	timeout := 5 * time.Second
	if quotaCfg.TimeoutMs > 0 {
		timeout = time.Duration(quotaCfg.TimeoutMs) * time.Millisecond
	}

	var store secretstore.Store
	if quotaCfg.TokenKeychain {
		s, err := secretstore.New()
		if err != nil {
			log.Warn().Err(err).Msg("keychain unavailable")
		} else {
			store = s
		}
	}
	token, trace := app.ResolveQuotaToken(quotaCfg, os.Getenv, timeout, app.RunTokenCommand, store)
	deps.Token = token
	deps.TokenTrace = trace
	log.Debug().Strs("sources", trace).Msg("token resolution")
	deps.Usage = zai.NewClient(quotaBaseURL(quotaCfg), token, timeout)
	return deps, nil
}

// builtinSecretScan adapts the built-in basic scanner to the guard runner
// signature.
func builtinSecretScan(_ context.Context, content []byte) (string, bool, error) {
	findings := secretscan.Scan(content)
	if len(findings) == 0 {
		return "", false, nil
	}
	var b strings.Builder
	for _, f := range findings {
		fmt.Fprintf(&b, "%s: line %d\n", f.Rule, f.Line)
	}
	return b.String(), true, nil
}

func quotaBaseURL(cfg config.Quota) string {
	if cfg.BaseURL != "" {
		return cfg.BaseURL
	}
	if v := os.Getenv("AGENTCTL_BASE_URL"); v != "" {
		return v
	}
	if v := os.Getenv("ANTHROPIC_BASE_URL"); v != "" {
		return config.PlanBaseURL(v)
	}
	return "https://api.z.ai"
}

func newStatuslineCmd(log zerolog.Logger) *cobra.Command {
	var noColor bool
	var width int
	var maxLines int
	var showCost bool
	var noGit bool
	cmd := &cobra.Command{
		Use:   "statusline",
		Short: "render status line (harness JSON on stdin)",
		RunE: func(cmd *cobra.Command, _ []string) error {
			deps, err := buildDeps(log, depsOptions{noColor: noColor, width: width, maxLines: maxLines, showCost: showCost, showGit: !noGit})
			if err != nil {
				return err
			}
			deps.TermWidth = func() int {
				// Claude Code reserves 4 columns around the status line
				return max(statusline.TerminalWidth()-4, 0)
			}
			return deps.RunStatusline(cmd.Context())
		},
	}
	cmd.Flags().BoolVar(&noColor, "no-color", os.Getenv("NO_COLOR") != "", "disable ANSI colors")
	cmd.Flags().IntVar(&width, "width", 10, "usage bar width in characters")
	cmd.Flags().IntVar(&maxLines, "max-lines", 2, "max rows the line may wrap into when narrow")
	cmd.Flags().BoolVar(&showCost, "cost", false, "show session cost segment")
	cmd.Flags().BoolVar(&noGit, "no-git", false, "hide worktree dir, branch, and dirty count")
	return cmd
}

func userHome() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return home
}

// gitInfo reads branch and dirty-entry count with a single git status call.
func gitInfo(dir string) (string, int, bool) {
	out, err := exec.Command("git", "-C", dir, "--no-optional-locks", "status", "--porcelain", "-b").Output() // #nosec G204 -- fixed argv; dir is only a path argument
	if err != nil {
		return "", 0, false
	}
	lines := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
	if len(lines) == 0 || !strings.HasPrefix(lines[0], "## ") {
		return "", 0, false
	}
	branch := strings.TrimPrefix(lines[0], "## ")
	if i := strings.Index(branch, "..."); i >= 0 {
		branch = branch[:i]
	}
	if i := strings.Index(branch, " ["); i >= 0 {
		branch = branch[:i]
	}
	branch = strings.TrimPrefix(branch, "No commits yet on ")
	return branch, len(lines) - 1, true
}

func newHookCmd(log zerolog.Logger) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "hook",
		Short: "harness hook entrypoints",
	}
	pre := &cobra.Command{
		Use:   "pretool-use",
		Short: "evaluate pre-tool-call policy (harness JSON on stdin)",
		RunE: func(cmd *cobra.Command, _ []string) error {
			deps, err := buildDeps(log, depsOptions{})
			if err != nil {
				return err
			}
			return deps.RunPreToolHook(cmd.Context())
		},
	}
	cmd.AddCommand(pre)
	return cmd
}

func newInstallCmd(_ zerolog.Logger) *cobra.Command {
	var force, dryRun, global bool
	cmd := &cobra.Command{
		Use:   "install [-g] [dir]",
		Short: "scaffold agentctl wiring into a repo or, with -g, into ~/.claude/settings.json",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			if global && len(args) > 0 {
				return errors.New("--global ignores the [dir] argument")
			}
			dir := ""
			if len(args) == 1 {
				dir = args[0]
			}
			opts := install.Options{Dir: dir, Force: force, Global: global, Color: os.Getenv("NO_COLOR") == ""}
			if dryRun {
				plan, err := install.Plan(opts)
				if err != nil {
					return err
				}
				fmt.Fprintf(os.Stdout, "would write %s\n", plan.Target)
				if plan.Changed {
					fmt.Fprint(os.Stdout, plan.Diff)
				} else {
					fmt.Fprintln(os.Stdout, "already up to date — no changes")
				}
				return nil
			}
			paths, err := install.Run(opts)
			if err != nil {
				return err
			}
			for _, p := range paths {
				fmt.Fprintf(os.Stdout, "wrote %s\n", p)
			}
			if global && !dryRun {
				actions, err := setup.Run(setup.Options{Force: force, HomeFiles: home.Files})
				if err != nil {
					return err
				}
				for _, a := range actions {
					fmt.Fprintln(os.Stdout, renderSetupAction(a, false))
				}
			}
			return nil
		},
	}
	cmd.Flags().BoolVarP(&global, "global", "g", false, "merge into ~/.claude/settings.json (hooks + statusline everywhere, permissions unioned, backup written)")
	cmd.Flags().BoolVar(&force, "force", false, "overwrite settings not managed by agentctl")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "print what would be written")
	return cmd
}

func newSetupCmd(_ zerolog.Logger) *cobra.Command {
	var force, dryRun, quiet bool
	cmd := &cobra.Command{
		Use:   "setup",
		Short: "converge ~/.agents wiring into ~/.claude (skills, constitution, shared memory)",
		RunE: func(_ *cobra.Command, _ []string) error {
			actions, err := setup.Run(setup.Options{Force: force, DryRun: dryRun, HomeFiles: home.Files})
			if err != nil {
				return err
			}
			if !quiet {
				for _, a := range actions {
					fmt.Fprintln(os.Stdout, renderSetupAction(a, dryRun))
				}
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "replace unmanaged destinations (old content moves to *.agentctl-backup)")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "print the plan without touching anything")
	cmd.Flags().BoolVar(&quiet, "quiet", false, "print nothing on success (for hooks)")
	return cmd
}

// renderSetupAction formats one convergence step; a dry run prefixes every
// mutation with "would".
func renderSetupAction(a setup.Action, dryRun bool) string {
	switch a.Op {
	case setup.OpUnchanged:
		return fmt.Sprintf("unchanged %s", a.Target)
	case setup.OpLink, setup.OpRelink:
		verb := "linked"
		if a.Op == setup.OpRelink {
			verb = "relinked"
		}
		if dryRun {
			verb = "would " + verb
		}
		return fmt.Sprintf("%s %s -> %s", verb, a.Target, a.Source)
	case setup.OpAdopt:
		verb := "adopted"
		if dryRun {
			verb = "would adopt"
		}
		return fmt.Sprintf("%s %s into %s", verb, a.Target, a.Source)
	case setup.OpReplace:
		verb := "replaced"
		if dryRun {
			verb = "would replace"
		}
		return fmt.Sprintf("%s %s -> %s (backup at %s)", verb, a.Target, a.Source, a.Backup)
	case setup.OpCreate:
		verb := "created"
		if dryRun {
			verb = "would create"
		}
		return fmt.Sprintf("%s %s", verb, a.Target)
	case setup.OpSync:
		verb := "synced"
		if dryRun {
			verb = "would sync"
		}
		return fmt.Sprintf("%s %s", verb, a.Target)
	case setup.OpSkip:
		return fmt.Sprintf("skipped %s: %s", a.Target, a.Reason)
	default:
		return fmt.Sprintf("%s %s", a.Op, a.Target)
	}
}

func newDoctorCmd(_ zerolog.Logger) *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "check tools, config, and quota token availability",
		RunE: func(_ *cobra.Command, _ []string) error {
			deps, err := buildDeps(logging.New(os.Stderr), depsOptions{})
			if err != nil {
				return err
			}
			return deps.RunDoctor(os.Stdout)
		},
	}
}

func newQuotaCmd(log zerolog.Logger) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "quota",
		Short: "subscription usage windows",
	}
	refresh := &cobra.Command{
		Use:   "refresh",
		Short: "fetch usage and update the cache",
		RunE: func(cmd *cobra.Command, _ []string) error {
			deps, err := buildDeps(log, depsOptions{})
			if err != nil {
				return err
			}
			return deps.RunQuotaRefresh(cmd.Context())
		},
	}
	show := &cobra.Command{
		Use:   "show",
		Short: "print cached usage windows",
		RunE: func(_ *cobra.Command, _ []string) error {
			deps, err := buildDeps(log, depsOptions{})
			if err != nil {
				return err
			}
			return deps.RunQuotaShow()
		},
	}
	cmd.AddCommand(refresh, show)
	return cmd
}

func newTokenCmd(log zerolog.Logger) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "token",
		Short: "quota token in the OS keychain",
	}
	load := func() (config.Quota, secretstore.Store, error) {
		file, fileWarnings, _ := config.Load(config.Paths())
		for _, w := range fileWarnings {
			log.Warn().Msg("config: " + w)
		}
		quota := config.Quota{}
		if file.Quota != nil {
			quota = *file.Quota
		}
		store, err := secretstore.New()
		if err != nil {
			return config.Quota{}, nil, err
		}
		return quota, store, nil
	}

	set := &cobra.Command{
		Use:   "set",
		Short: "read the token from stdin and store it",
		RunE: func(cmd *cobra.Command, _ []string) error {
			raw, err := io.ReadAll(io.LimitReader(os.Stdin, 1<<20))
			if err != nil {
				return fmt.Errorf("read stdin: %w", err)
			}
			token := strings.TrimSpace(string(raw))
			if token == "" {
				return errors.New("empty token on stdin — pipe it, e.g. pbpaste | agentctl token set")
			}
			quota, store, err := load()
			if err != nil {
				return err
			}
			ref := app.KeychainRef(quota)
			if err := store.Set(cmd.Context(), ref, token); err != nil {
				return err
			}
			fmt.Fprintf(os.Stdout, "token stored (%s/%s)\n", ref.Service, ref.Account)
			path, err := config.EnsureTokenKeychain(config.UserPaths())
			if err != nil {
				log.Warn().Err(err).Msg("could not enable token_keychain in config")
				return nil
			}
			fmt.Fprintf(os.Stdout, "token_keychain enabled in %s\n", path)
			return nil
		},
	}
	get := &cobra.Command{
		Use:   "get",
		Short: "print the stored token",
		RunE: func(cmd *cobra.Command, _ []string) error {
			quota, store, err := load()
			if err != nil {
				return err
			}
			token, err := store.Get(cmd.Context(), app.KeychainRef(quota))
			if err != nil {
				return err
			}
			fmt.Fprintln(os.Stdout, token)
			return nil
		},
	}
	del := &cobra.Command{
		Use:   "delete",
		Short: "remove the stored token",
		RunE: func(cmd *cobra.Command, _ []string) error {
			quota, store, err := load()
			if err != nil {
				return err
			}
			if err := store.Delete(cmd.Context(), app.KeychainRef(quota)); err != nil {
				return err
			}
			fmt.Fprintln(os.Stdout, "token deleted")
			return nil
		},
	}
	cmd.AddCommand(set, get, del)
	return cmd
}

func newAuditCmd(log zerolog.Logger) *cobra.Command {
	show := &cobra.Command{
		Use:   "show",
		Short: "print recent hook decisions",
		RunE: func(cmd *cobra.Command, _ []string) error {
			limit, _ := cmd.Flags().GetInt("limit")
			noColor, _ := cmd.Flags().GetBool("no-color")
			deps, err := buildDeps(log, depsOptions{noColor: noColor})
			if err != nil {
				return err
			}
			return deps.RunAuditShow(limit)
		},
	}
	show.Flags().IntP("limit", "n", 20, "how many recent entries to print")
	show.Flags().Bool("no-color", os.Getenv("NO_COLOR") != "", "disable ANSI colors")

	stats := &cobra.Command{
		Use:   "stats",
		Short: "count decisions per rule",
		RunE: func(_ *cobra.Command, _ []string) error {
			deps, err := buildDeps(log, depsOptions{})
			if err != nil {
				return err
			}
			return deps.RunAuditStats()
		},
	}
	cmd := &cobra.Command{
		Use:   "audit",
		Short: "inspect the hook decision log",
	}
	cmd.AddCommand(show, stats)
	return cmd
}

func newGuardCmd(log zerolog.Logger) *cobra.Command {
	secrets := &cobra.Command{
		Use:   "secrets",
		Short: "scan the changed file for secrets (PostToolUse hook; gitleaks ≥ 8.18)",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if _, err := exec.LookPath("gitleaks"); err != nil {
				log.Warn().Msg("gitleaks not installed — using the built-in basic scanner (brew install gitleaks for full rulesets)")
			}
			deps, err := buildDeps(log, depsOptions{})
			if err != nil {
				return err
			}
			if err := deps.RunSecretGuard(cmd.Context()); err != nil {
				if errors.Is(err, app.ErrSecretsFound) {
					log.Error().Msg(err.Error())
					os.Exit(2)
				}
				return err
			}
			return nil
		},
	}
	cmd := &cobra.Command{
		Use:   "guard",
		Short: "post-execution guards",
	}
	redact := &cobra.Command{
		Use:   "redact",
		Short: "mask secrets in tool output (PostToolUse hook)",
		RunE: func(cmd *cobra.Command, _ []string) error {
			deps, err := buildDeps(log, depsOptions{})
			if err != nil {
				return err
			}
			return deps.RunRedact(cmd.Context())
		},
	}
	cmd.AddCommand(secrets, redact)
	return cmd
}

func newRulesCmd(log zerolog.Logger) *cobra.Command {
	list := &cobra.Command{
		Use:   "list",
		Short: "print effective rules",
		RunE: func(_ *cobra.Command, _ []string) error {
			deps, err := buildDeps(log, depsOptions{})
			if err != nil {
				return err
			}
			for _, r := range deps.Rules.Rules() {
				tools := strings.Join(r.Tools, ",")
				if tools == "" {
					tools = "any"
				}
				fmt.Fprintf(os.Stdout, "%s (%s, %s) %s\n  %s\n", r.ID, r.Decision, r.Source, tools, r.Reason)
			}
			return nil
		},
	}
	test := &cobra.Command{
		Use:   "test",
		Short: "evaluate a synthetic tool call against the rules",
		RunE: func(cmd *cobra.Command, _ []string) error {
			tool, _ := cmd.Flags().GetString("tool")
			command, _ := cmd.Flags().GetString("command")
			file, _ := cmd.Flags().GetString("file")

			cfg, cfgWarnings, _ := config.Load(config.Paths())
			for _, w := range cfgWarnings {
				log.Warn().Msg("config: " + w)
			}
			ruleSet, ruleWarnings, err := rules.Load(rules.Options{
				IncludeDefaults: cfg.Defaults == nil || *cfg.Defaults,
				Overrides:       cfg.Rules,
			})
			for _, w := range ruleWarnings {
				log.Warn().Msg("rules: " + w)
			}
			if err != nil {
				return fmt.Errorf("load rules: %w", err)
			}

			command = strings.TrimSpace(command)
			rule, matched := ruleSet.Evaluate(rules.Input{ToolName: tool, Command: command, FilePath: file})
			if !matched {
				fmt.Fprintln(os.Stdout, "no rule matched — allow")
				return nil
			}
			fmt.Fprintf(os.Stdout, "%s (%s)\n%s\n", rule.ID, rule.Decision, rule.Reason)
			if rule.TranslateTo != "" && rule.Decision == rules.DecisionDeny {
				if rewritten, ok := translate.For(rule.TranslateTo, command); ok {
					fmt.Fprintf(os.Stdout, "rewritten: %s\n", rewritten)
				} else {
					fmt.Fprintln(os.Stdout, "no automatic rewrite for this invocation")
				}
			}
			return nil
		},
	}
	test.Flags().String("tool", "Bash", "tool name")
	test.Flags().String("command", "", "shell command to evaluate")
	test.Flags().String("file", "", "file path to evaluate")

	cmd := &cobra.Command{
		Use:   "rules",
		Short: "policy rule inspection",
	}
	cmd.AddCommand(list, test)
	return cmd
}
