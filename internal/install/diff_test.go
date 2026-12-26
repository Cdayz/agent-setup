package install_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/cdayz/agents-setup/internal/install"
)

func TestDiffMarksChangesWithHunkHeader(t *testing.T) {
	d := install.Diff("s.json", []byte("a\nb\n"), []byte("a\nc\nb\n"), false)
	require.Contains(t, d, "@@ -1,2 +1,3 @@")
	require.Contains(t, d, "+c")
	require.Contains(t, d, "\n b", "b survives as context — the LCS may insert instead of delete")
	require.NotContains(t, d, "\n-b")
}

func TestDiffIdenticalIsEmpty(t *testing.T) {
	require.Empty(t, install.Diff("s", []byte("x\n"), []byte("x\n"), false))
}

func TestDiffFreshFileIsAllAdditions(t *testing.T) {
	d := install.Diff("s", nil, []byte("x\ny\n"), false)
	require.Contains(t, d, "@@ -0,0 +1,2 @@")
	require.Contains(t, d, "+x")
	require.Contains(t, d, "+y")
}

func TestDiffColorizesWhenEnabled(t *testing.T) {
	d := install.Diff("s", []byte("a\n"), []byte("b\n"), true)
	require.Contains(t, d, "\033[32m+b")
	require.Contains(t, d, "\033[31m-a")
	require.Contains(t, d, "\033[36m@@")
}

func TestDiffNoColorWhenDisabled(t *testing.T) {
	d := install.Diff("s", []byte("a\n"), []byte("b\n"), false)
	require.NotContains(t, d, "\033[")
}
