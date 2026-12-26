package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/cdayz/agents-setup/internal/audit"
)

// ErrSecretsFound marks a guard failure; the CLI maps it to exit code 2 so
// the harness surfaces the reason to the model.
var ErrSecretsFound = errors.New("gitleaks: potential secrets in the written file")

// SecretScanRunner scans file content and reports findings output with
// leaked=true when secrets were detected.
type SecretScanRunner func(ctx context.Context, content []byte) (findings string, leaked bool, err error)

// RunGitleaks is the production scanner: gitleaks stdin (gitleaks ≥ 8.18),
// exit code 1 means leaks found.
func RunGitleaks(ctx context.Context, content []byte) (string, bool, error) {
	cmd := exec.CommandContext(ctx, "gitleaks", "stdin")
	cmd.Stdin = bytes.NewReader(content)
	out, err := cmd.Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
			return string(out), true, nil
		}
		return "", false, err
	}
	return string(out), false, nil
}

// isTestArtifact reports whether the path looks like a test fixture —
// test files contain token-shaped strings by design, so the guard skips
// them instead of crying wolf.
func isTestArtifact(path string) bool {
	if strings.HasSuffix(path, "_test.go") {
		return true
	}
	for part := range strings.SplitSeq(filepath.ToSlash(path), "/") {
		switch part {
		case "testdata", "fixtures", "fixture", "__fixtures__":
			return true
		}
	}
	return false
}

// RunSecretGuard reads a PostToolUse payload from stdin, scans the touched
// file and returns ErrSecretsFound when gitleaks flags it. Anything else —
// non-file tools, unreadable files, missing gitleaks — is a silent no-op.
func (d Deps) RunSecretGuard(ctx context.Context) error {
	raw, _ := io.ReadAll(io.LimitReader(d.Stdin, stdinLimitBytes))
	call, err := d.PreTool.DecodePreToolCall(raw)
	if err != nil || call.FilePath == "" {
		return nil //nolint:nilerr // unparsable input — fail open
	}
	if isTestArtifact(call.FilePath) {
		d.Log.Debug().Str("file", call.FilePath).Msg("secret guard skipped: test artifact")
		return nil
	}
	content, err := os.ReadFile(call.FilePath)
	if err != nil || len(content) == 0 {
		return nil //nolint:nilerr // unreadable file — nothing to scan
	}
	if d.SecretScan == nil {
		return nil
	}
	findings, leaked, err := d.SecretScan(ctx, content)
	if err != nil {
		d.Log.Warn().Err(err).Msg("secret guard skipped (is gitleaks installed and ≥ 8.18?)")
		return nil
	}
	if !leaked {
		return nil
	}
	d.Audit.Record(audit.Entry{
		SessionID: call.SessionID,
		ToolName:  call.ToolName,
		Decision:  "deny",
		RuleID:    "secret-guard",
		Detail:    call.FilePath,
	})
	return fmt.Errorf("%w: %s\n%s", ErrSecretsFound, call.FilePath, findings)
}
