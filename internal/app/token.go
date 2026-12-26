package app

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/cdayz/agents-setup/internal/config"
)

// TokenCommandRunner executes a configured shell command and returns stdout.
type TokenCommandRunner func(ctx context.Context, command string, timeout time.Duration) (string, error)

// RunTokenCommand is the production runner: sh -c with a hard timeout.
func RunTokenCommand(ctx context.Context, command string, timeout time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "sh", "-c", command).Output()
	if err != nil {
		return "", fmt.Errorf("token command: %w", err)
	}
	return string(out), nil
}

// ResolveQuotaToken walks the token sources in order and returns the first
// non-empty token: quota.token_file, quota.token_command (sh -c, mirrors the
// harness apiKeyHelper pattern), AGENTCTL_QUOTA_TOKEN, ANTHROPIC_AUTH_TOKEN.
// A configured source that fails or yields nothing falls through to the next.
func ResolveQuotaToken(cfg config.Quota, getenv func(string) string, timeout time.Duration, run TokenCommandRunner) string {
	if cfg.TokenFile != "" {
		if raw, err := os.ReadFile(cfg.TokenFile); err == nil {
			if token := strings.TrimSpace(string(raw)); token != "" {
				return token
			}
		}
	}
	if cfg.TokenCommand != "" && run != nil {
		if out, err := run(context.Background(), cfg.TokenCommand, timeout); err == nil {
			if token := strings.TrimSpace(out); token != "" {
				return token
			}
		}
	}
	if v := getenv("AGENTCTL_QUOTA_TOKEN"); v != "" {
		return v
	}
	return getenv("ANTHROPIC_AUTH_TOKEN")
}
