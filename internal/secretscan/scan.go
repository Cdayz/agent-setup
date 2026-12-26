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

// Match is one detected secret with its matched text, for redaction.
type Match struct {
	Rule string
	Text string
	Line int
}

// exampleTokens are documented sample credentials (AWS docs and similar);
// flagging them is pure noise.
var exampleTokens = map[string]bool{
	"AKIAIOSFODNN7EXAMPLE": true,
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

// matchLine returns the non-example secret matches on a single line.
func matchLine(line string, lineNo int) []Match {
	var out []Match
	for _, p := range patterns {
		for _, loc := range p.re.FindAllStringIndex(line, -1) {
			text := line[loc[0]:loc[1]]
			if exampleTokens[strings.TrimSpace(text)] {
				continue
			}
			out = append(out, Match{Rule: p.rule, Text: text, Line: lineNo})
		}
	}
	return out
}

// Scan returns findings with 1-based line numbers, in file order.
func Scan(content []byte) []Finding {
	var out []Finding
	lineNo := 0
	for line := range strings.SplitSeq(string(content), "\n") {
		lineNo++
		for _, m := range matchLine(line, lineNo) {
			out = append(out, Finding{Rule: m.Rule, Line: m.Line})
		}
	}
	return out
}

// Redact returns the content with every detected secret replaced by a
// REDACTED marker, plus the matches it removed.
func Redact(content []byte) (string, []Match) {
	var matches []Match
	var b strings.Builder
	lineNo := 0
	for line := range strings.SplitSeq(string(content), "\n") {
		lineNo++
		if lineNo > 1 {
			b.WriteByte('\n')
		}
		for _, p := range patterns {
			line = p.re.ReplaceAllStringFunc(line, func(found string) string {
				for _, m := range matchLine(found, lineNo) {
					matches = append(matches, m)
					return "[REDACTED " + m.Rule + "]"
				}
				return found
			})
		}
		b.WriteString(line)
	}
	return b.String(), matches
}
