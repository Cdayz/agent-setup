// Package secretscan is a small built-in best-effort secret detector used
// as the fallback when gitleaks is not installed. Patterns are kept narrow
// on purpose: false positives in the guard are worse than missed exotics.
package secretscan

import (
	"regexp"
	"strings"
)

type Finding struct {
	Rule string
	Line int
}

var patterns = []struct {
	rule string
	re   *regexp.Regexp
}{
	{"aws-access-key", regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b`)},
	{"github-pat", regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9]{36,}\b`)},
	{"github-fine-grained", regexp.MustCompile(`\bgithub_pat_[A-Za-z0-9_]{80,}\b`)},
	{"gitlab-pat", regexp.MustCompile(`\bglpat-[A-Za-z0-9_-]{20,}\b`)},
	{"slack-token", regexp.MustCompile(`\bxox[baprs]-[A-Za-z0-9-]{10,}\b`)},
	{"google-api-key", regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{35}\b`)},
	{"openai-key", regexp.MustCompile(`\bsk-proj-[A-Za-z0-9_-]{20,}\b`)},
	{"anthropic-key", regexp.MustCompile(`\bsk-ant-[A-Za-z0-9_-]{20,}\b`)},
	{"stripe-key", regexp.MustCompile(`\b(?:sk|pk)_(?:live|test)_[0-9a-zA-Z]{20,}\b`)},
	{"private-key-header", regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY( BLOCK)?-----`)},
}

// Scan returns findings with 1-based line numbers, in file order.
func Scan(content []byte) []Finding {
	var out []Finding
	lineNo := 0
	for line := range strings.SplitSeq(string(content), "\n") {
		lineNo++
		for _, p := range patterns {
			if p.re.MatchString(line) {
				out = append(out, Finding{Rule: p.rule, Line: lineNo})
			}
		}
	}
	return out
}
