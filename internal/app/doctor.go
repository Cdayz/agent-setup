package app

import (
	"fmt"
	"io"
	"os/exec"
	"runtime"
	"slices"
	"strings"
)

// Check is one doctor report row.
type Check struct {
	Name     string
	Purpose  string
	Hint     string
	Required bool
	Found    bool
}

// DoctorRows builds the tool checklist for the current platform. lookPath is
// usually exec.LookPath; injected in tests.
func DoctorRows(lookPath func(string) (string, error), goos string) []Check {
	rows := []Check{
		{Name: "rg", Purpose: "the hook teaches the model to use it", Hint: "brew install ripgrep / apt install ripgrep", Required: true},
		{Name: "fd", Purpose: "the hook teaches the model to use it", Hint: "brew install fd / apt install fd-find", Required: true},
		{Name: "uv", Purpose: "the hook rewrites python/pip into uv", Hint: "brew install uv / curl -LsSf astral.sh/uv/install.sh | sh", Required: true},
		{Name: "pre-commit", Purpose: "repo hooks runner", Hint: "uv tool install pre-commit", Required: false},
		{Name: "prek", Purpose: "fast pre-commit alternative", Hint: "uv tool install prek", Required: false},
		{Name: "ast-grep", Purpose: "structural search the hook points to", Hint: "brew install ast-grep / npm i -g @ast-grep/cli", Required: false},
		{Name: "ast-index", Purpose: "symbol search and refs/usages", Hint: "see the ast-index docs", Required: false},
		{Name: "git", Purpose: "statusline branch and dirty count", Hint: "xcode-select --install / apt install git", Required: true},
		{Name: "gitleaks", Purpose: "secret guard (built-in basic scanner is the fallback, needs ≥ 8.18)", Hint: "brew install gitleaks / go install github.com/gitleaks/gitleaks/v8@latest", Required: false},
		{Name: "staticcheck", Purpose: "`task lint`", Hint: "go install honnef.co/go/tools/cmd/staticcheck@latest", Required: false},
		{Name: "gosec", Purpose: "`task security`", Hint: "go install github.com/securego/gosec/v2/cmd/gosec@latest", Required: false},
		{Name: "govulncheck", Purpose: "`task security`", Hint: "go install golang.org/x/vuln/cmd/govulncheck@latest", Required: false},
	}
	if goos == "linux" {
		rows = append(rows, Check{Name: "secret-tool", Purpose: "keychain storage for the quota token", Hint: "apt install libsecret-tools", Required: true})
	}
	for i := range rows {
		if _, err := lookPath(rows[i].Name); err == nil {
			rows[i].Found = true
		}
	}
	return rows
}

// TokenSummary picks the source name from a token resolution trace.
func TokenSummary(trace []string) string {
	for _, entry := range slices.Backward(trace) {
		if source, ok := strings.CutSuffix(entry, ": ok"); ok {
			return source
		}
	}
	return ""
}

func (d Deps) RunDoctor(w io.Writer) error {
	look := d.LookPath
	if look == nil {
		look = exec.LookPath
	}
	for _, c := range DoctorRows(look, runtime.GOOS) {
		mark := "✗"
		if c.Found {
			mark = "✓"
		}
		req := "optional"
		if c.Required {
			req = "required"
		}
		fmt.Fprintf(w, "%s %-12s %-8s %s — %s\n", mark, c.Name, req, c.Purpose, c.Hint)
	}
	source := TokenSummary(d.TokenTrace)
	if d.Token != "" {
		fmt.Fprintf(w, "✓ %-12s %-8s resolved via %s\n", "quota-token", "ok", source)
	} else {
		fmt.Fprintf(w, "✗ %-12s %-8s run: agentctl token set (or set quota.token_command/token_file)\n", "quota-token", "missing")
	}
	return nil
}
