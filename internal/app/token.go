package app

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/cdayz/agents-setup/internal/config"
	"github.com/cdayz/agents-setup/internal/secretstore"
)

// TokenCommandRunner executes a configured shell command and returns stdout.
type TokenCommandRunner func(ctx context.Context, command string, timeout time.Duration) (string, error)

// RunTokenCommand is the production runner: sh -c with a hard timeout.
func RunTokenCommand(ctx context.Context, command string, timeout time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "sh", "-c", command).Output() // #nosec G204 -- token_command is operator config (apiKeyHelper pattern)
	if err != nil {
		return "", fmt.Errorf("token command: %w", err)
	}
	return string(out), nil
}

// TokenTrace records what each configured token source yielded, for debug
// output.
type TokenTrace []string

// ResolveQuotaToken walks the token sources in order and returns the first
// non-empty token: quota.token_file, quota.token_command (sh -c), the OS
// keychain when quota.token_keychain is set, then AGENTCTL_QUOTA_TOKEN and
// ANTHROPIC_AUTH_TOKEN. A configured source that fails or yields nothing
// falls through to the next.
func ResolveQuotaToken(cfg config.Quota, getenv func(string) string, timeout time.Duration, run TokenCommandRunner, store secretstore.Store) (string, TokenTrace) {
	var trace TokenTrace
	if cfg.TokenFile != "" {
		raw, err := os.ReadFile(cfg.TokenFile)
		switch {
		case err != nil:
			trace = append(trace, "token_file: unreadable")
		case strings.TrimSpace(string(raw)) != "":
			trace = append(trace, "token_file: ok")
			return strings.TrimSpace(string(raw)), trace
		default:
			trace = append(trace, "token_file: empty")
		}
	}
	if cfg.TokenCommand != "" && run != nil {
		out, err := run(context.Background(), cfg.TokenCommand, timeout)
		switch {
		case err != nil:
			trace = append(trace, fmt.Sprintf("token_command: failed: %v", err))
		case strings.TrimSpace(out) != "":
			trace = append(trace, "token_command: ok")
			return strings.TrimSpace(out), trace
		default:
			trace = append(trace, "token_command: empty output")
		}
	}
	switch {
	case cfg.TokenKeychain && store == nil:
		trace = append(trace, "keychain: unavailable on this OS")
	case cfg.TokenKeychain:
		token, err := store.Get(context.Background(), KeychainRef(cfg))
		switch {
		case err != nil:
			trace = append(trace, fmt.Sprintf("keychain: failed: %v", err))
		case strings.TrimSpace(token) != "":
			trace = append(trace, "keychain: ok")
			return strings.TrimSpace(token), trace
		default:
			trace = append(trace, "keychain: empty")
		}
	}
	if v := getenv("AGENTCTL_QUOTA_TOKEN"); v != "" {
		trace = append(trace, "AGENTCTL_QUOTA_TOKEN: ok")
		return v, trace
	}
	if v := getenv("ANTHROPIC_AUTH_TOKEN"); v != "" {
		trace = append(trace, "ANTHROPIC_AUTH_TOKEN: ok")
		return v, trace
	}
	trace = append(trace, "ANTHROPIC_AUTH_TOKEN: empty")
	return "", trace
}

// KeychainRef resolves the secretstore coordinates from config, with defaults.
func KeychainRef(cfg config.Quota) secretstore.Ref {
	service := cfg.KeychainService
	if service == "" {
		service = "agentctl"
	}
	account := cfg.KeychainAccount
	if account == "" {
		account = "quota-token"
	}
	return secretstore.Ref{Service: service, Account: account}
}
