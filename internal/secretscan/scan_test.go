package secretscan_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/cdayz/agents-setup/internal/secretscan"
)

func TestScanDetectsKnownTokenShapes(t *testing.T) {
	content := []byte(`# a clean comment
aws_id = "AKIAABCDEFGHIJKLMNOP"
github = "ghp_16C7e42F292c6912E7710c838347Ae178B4a"
key_header = "-----BEGIN RSA PRIVATE KEY-----"
clean_line = "just some ordinary value"
`)
	findings := secretscan.Scan(content)

	rules := map[string]int{}
	for _, f := range findings {
		rules[f.Rule] = f.Line
	}
	require.Equal(t, 2, rules["aws-access-key"])
	require.Equal(t, 3, rules["github-pat"])
	require.Equal(t, 4, rules["private-key-header"])
	require.NotContains(t, rules, "", findings)
}

func TestScanAllowsKnownExampleTokens(t *testing.T) {
	require.Empty(t, secretscan.Scan([]byte(`access_key = "AKIAIOSFODNN7EXAMPLE"`)))
}

func TestScanCleanContentHasNoFindings(t *testing.T) {
	content := []byte(`password = "correct horse battery staple"
api_key = read_env("API_KEY")
AKIA = "too short to be real"
rg -n AKIASOMETHING docs/README.md
`)
	require.Empty(t, secretscan.Scan(content))
}

func TestRedactMasksSecretsAndReportsMatches(t *testing.T) {
	content := []byte("token = AKIAABCDEFGHIJKLMNOP\nclean line\n")
	out, matches := secretscan.Redact(content)
	require.Contains(t, out, "[REDACTED aws-access-key]")
	require.NotContains(t, out, "AKIAABCDEFGHIJKLMNOP")
	require.Contains(t, out, "clean line")
	require.Len(t, matches, 1)
	require.Equal(t, "aws-access-key", matches[0].Rule)
	require.Equal(t, 1, matches[0].Line)
}

func TestRedactKeepsCleanContentIntact(t *testing.T) {
	out, matches := secretscan.Redact([]byte("clean\nalso clean\n"))
	require.Equal(t, "clean\nalso clean\n", out)
	require.Empty(t, matches)
}
