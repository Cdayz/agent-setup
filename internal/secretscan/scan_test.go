package secretscan_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/cdayz/agents-setup/internal/secretscan"
)

func TestScanDetectsKnownTokenShapes(t *testing.T) {
	content := []byte(`# a clean comment
aws_id = "AKIAIOSFODNN7EXAMPLE"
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

func TestScanCleanContentHasNoFindings(t *testing.T) {
	content := []byte(`password = "correct horse battery staple"
api_key = read_env("API_KEY")
AKIA = "too short to be real"
rg -n AKIASOMETHING docs/README.md
`)
	require.Empty(t, secretscan.Scan(content))
}
