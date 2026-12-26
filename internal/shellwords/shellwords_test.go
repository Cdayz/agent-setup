package shellwords_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/cdayz/agents-setup/internal/shellwords"
)

func TestSplitQuotesAndOperators(t *testing.T) {
	tokens, ok := shellwords.Split(`grep -n "two words" . | head`)
	require.True(t, ok)
	require.Equal(t, []string{"grep", "-n", "two words", ".", "|", "head"}, tokens)
}

func TestSplitPreservesExpansionSource(t *testing.T) {
	tokens, ok := shellwords.Split(`rg "$PAT" .`)
	require.True(t, ok)
	require.Equal(t, []string{"rg", "$PAT", "."}, tokens)
}

func TestSplitStripsSingleQuotes(t *testing.T) {
	tokens, ok := shellwords.Split(`grep -F 'a(b)' .`)
	require.True(t, ok)
	require.Equal(t, []string{"grep", "-F", "a(b)", "."}, tokens)
}

func TestSplitDoubleQuotedKeepsLiteralText(t *testing.T) {
	tokens, ok := shellwords.Split(`rg "keep -n as-is" .`)
	require.True(t, ok)
	require.Equal(t, []string{"rg", "keep -n as-is", "."}, tokens)
}

func TestSplitUnterminatedQuoteFails(t *testing.T) {
	_, ok := shellwords.Split(`grep "foo`)
	require.False(t, ok)
}

func TestSplitUnclosedExpansionFails(t *testing.T) {
	_, ok := shellwords.Split(`echo "${foo`)
	require.False(t, ok)
}
