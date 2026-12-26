package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/rs/zerolog"
	"github.com/spf13/cobra"

	"github.com/cdayz/agents-setup/internal/app"
	"github.com/cdayz/agents-setup/internal/audit"
	"github.com/cdayz/agents-setup/internal/config"
	"github.com/cdayz/agents-setup/internal/harness/claudecode"
	"github.com/cdayz/agents-setup/internal/logging"
	"github.com/cdayz/agents-setup/internal/rules"
	"github.com/cdayz/agents-setup/internal/secretstore"
	"github.com/cdayz/agents-setup/internal/usage"
	"github.com/cdayz/agents-setup/internal/usage/zai"
)

const version = "0.2.0"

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
	)
	return root
}

type depsOptions struct {
	noColor bool
	width   int
}

func buildDeps(log zerolog.Logger, opts depsOptions) (app.Deps, error) {
	cfg, cfgErr := config.Load(config.Paths())
	if cfgErr != nil {
		log.Warn().Err(cfgErr).Msg("config load failed; using defaults")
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
		Log:      log,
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
	if log.Debug().Enabled() {
		log.Debug().Strs("sources", trace).Msg("token resolution")
	}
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

func newStatuslineCmd(log zerolog.Logger) *cobra.Command {
	var noColor bool
	var width int
	cmd := &cobra.Command{
		Use:   "statusline",
		Short: "render status line (harness JSON on stdin)",
		RunE: func(cmd *cobra.Command, _ []string) error {
			deps, err := buildDeps(log, depsOptions{noColor: noColor, width: width})
			if err != nil {
				return err
			}
			return deps.RunStatusline(cmd.Context())
		},
	}
	cmd.Flags().BoolVar(&noColor, "no-color", os.Getenv("NO_COLOR") != "", "disable ANSI colors")
	cmd.Flags().IntVar(&width, "width", 10, "usage bar width in characters")
	return cmd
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
		RunE: func(cmd *cobra.Command, _ []string) error {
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
		file, err := config.Load(config.Paths())
		if err != nil {
			log.Warn().Err(err).Msg("config load failed; using defaults")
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

func newRulesCmd(log zerolog.Logger) *cobra.Command {
	list := &cobra.Command{
		Use:   "list",
		Short: "print effective rules",
		RunE: func(cmd *cobra.Command, _ []string) error {
			deps, err := buildDeps(log, depsOptions{})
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
		},
	}
	return &cobra.Command{
		Use:   "rules",
		Short: "policy rule inspection",
		RunE:  list.RunE,
	}
}
