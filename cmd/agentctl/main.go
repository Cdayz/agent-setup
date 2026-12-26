package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/cdayz/agents-setup/internal/app"
	"github.com/cdayz/agents-setup/internal/audit"
	"github.com/cdayz/agents-setup/internal/config"
	"github.com/cdayz/agents-setup/internal/harness/claudecode"
	"github.com/cdayz/agents-setup/internal/rules"
	"github.com/cdayz/agents-setup/internal/usage"
	"github.com/cdayz/agents-setup/internal/usage/zai"
)

const version = "0.1.0"

const usageText = `agentctl — agent harness guardrails and status

Usage:
  agentctl statusline [-no-color] [-width N]      render status line (harness JSON on stdin)
  agentctl hook pretool-use                       evaluate pre-tool-call policy (harness JSON on stdin)
  agentctl quota refresh | show                   fetch / print subscription usage windows
  agentctl rules list                             print effective rules
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usageText)
		os.Exit(2)
	}
	ctx := context.Background()
	var err error
	switch os.Args[1] {
	case "statusline":
		err = runStatusline(ctx, os.Args[2:])
	case "hook":
		err = runHook(ctx, os.Args[2:])
	case "quota":
		err = runQuota(ctx, os.Args[2:])
	case "rules":
		err = runRules(os.Args[2:])
	case "version", "--version", "-v":
		fmt.Println("agentctl " + version)
	default:
		fmt.Fprint(os.Stderr, usageText)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "agentctl:", err)
		os.Exit(1)
	}
}

type depsOptions struct {
	noColor bool
	width   int
}

func buildDeps(opts depsOptions) (app.Deps, error) {
	cfg, cfgErr := config.Load(config.Paths())
	if cfgErr != nil {
		fmt.Fprintln(os.Stderr, "agentctl: config:", cfgErr)
	}

	ruleSet, err := rules.Load(rules.Options{
		IncludeDefaults: cfg.Defaults == nil || *cfg.Defaults,
		Overrides:       cfg.Rules,
	})
	if err != nil {
		return app.Deps{}, fmt.Errorf("load rules: %w", err)
	}

	deps := app.Deps{
		Stdin:    os.Stdin,
		Stdout:   os.Stdout,
		Stderr:   os.Stderr,
		PreTool:  claudecode.PreTool{},
		Status:   claudecode.Status{},
		Rules:    ruleSet,
		CacheTTL: time.Minute,
		Now:      time.Now,
		Width:    opts.width,
		NoColor:  opts.noColor,
		Audit:    audit.Disabled(),
	}

	if cfg.Audit == nil || *cfg.Audit {
		if path, err := audit.DefaultPath(); err == nil {
			deps.Audit = audit.New(path)
		}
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
	token := app.ResolveQuotaToken(quotaCfg, os.Getenv, timeout, app.RunTokenCommand)
	deps.Usage = zai.NewClient(quotaBaseURL(quotaCfg), token, timeout)
	return deps, nil
}

func quotaBaseURL(cfg config.Quota) string {
	if cfg.BaseURL != "" {
		return cfg.BaseURL
	}
	if v := os.Getenv("AGENTCTL_BASE_URL"); v != "" {
		return v
	}
	if v := os.Getenv("ANTHROPIC_BASE_URL"); v != "" {
		return v
	}
	return "https://api.z.ai"
}

func runStatusline(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("statusline", flag.ContinueOnError)
	noColor := fs.Bool("no-color", os.Getenv("NO_COLOR") != "", "disable ANSI colors")
	width := fs.Int("width", 10, "usage bar width in characters")
	if err := fs.Parse(args); err != nil {
		return err
	}
	deps, err := buildDeps(depsOptions{noColor: *noColor, width: *width})
	if err != nil {
		return err
	}
	return deps.RunStatusline(ctx)
}

func runHook(ctx context.Context, args []string) error {
	if len(args) != 1 || args[0] != "pretool-use" {
		return fmt.Errorf("usage: agentctl hook pretool-use")
	}
	deps, err := buildDeps(depsOptions{})
	if err != nil {
		return err
	}
	return deps.RunPreToolHook(ctx)
}

func runQuota(ctx context.Context, args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: agentctl quota refresh|show")
	}
	deps, err := buildDeps(depsOptions{})
	if err != nil {
		return err
	}
	switch args[0] {
	case "refresh":
		return deps.RunQuotaRefresh(ctx)
	case "show":
		return deps.RunQuotaShow()
	default:
		return fmt.Errorf("usage: agentctl quota refresh|show")
	}
}

func runRules(args []string) error {
	if len(args) != 1 || args[0] != "list" {
		return fmt.Errorf("usage: agentctl rules list")
	}
	deps, err := buildDeps(depsOptions{})
	if err != nil {
		return err
	}
	for _, r := range deps.Rules.Rules() {
		tools := strings.Join(r.Tools, ",")
		if tools == "" {
			tools = "any"
		}
		fmt.Fprintf(os.Stdout, "%s (%s) %s\n  %s\n", r.ID, r.Decision, tools, r.Reason)
	}
	return nil
}
