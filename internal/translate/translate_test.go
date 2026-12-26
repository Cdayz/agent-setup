package translate_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/cdayz/agents-setup/internal/translate"
)

func TestGrepToRipgrep(t *testing.T) {
	tests := []struct {
		name    string
		command string
		want    string
		wantOK  bool
	}{
		{"plain search", "grep -n foo .", "rg -n -- foo .", true},
		{"recursive cluster", "grep -rn foo src/", "rg -n -- foo src/", true},
		{"case insensitive", "grep -in foo .", "rg -n -i -- foo .", true},
		{"separate flags", "grep -r -i -l bar testdata", "rg -i -l -- bar testdata", true},
		{"word match", "grep -wn foo .", "rg -n -w -- foo .", true},
		{"count", "grep -c foo main.go", "rg -c -- foo main.go", true},
		{"fixed strings", "grep -F 'a(b)' .", "rg -F -- 'a(b)' .", true},
		{"fgrep program", "fgrep -n 'a(b)' .", "rg -n -F -- 'a(b)' .", true},
		{"egrep program", "egrep -n 'a+' .", "rg -n -- a+ .", true},
		{"e flag", "grep -n -e foo -e bar .", "rg -n -e foo -e bar -- .", true},
		{"attached e value", "grep -ne foo .", "rg -n -e foo -- .", true},
		{"include glob", "grep -rn --include='*.go' foo .", "rg -n -g '*.go' -- foo .", true},
		{"exclude glob", "grep -rn --exclude='*_test.go' foo .", "rg -n -g '!*_test.go' -- foo .", true},
		{"context attached", "grep -nC2 foo .", "rg -n -C 2 -- foo .", true},
		{"context separate", "grep -n -B 3 foo .", "rg -n -B 3 -- foo .", true},
		{"quoted pattern", `grep -n "two words" .`, "rg -n -- 'two words' .", true},
		{"git grep", "git grep -n foo", "rg -n -- foo", true},
		{"no line numbers", "grep foo .", "rg -- foo .", true},
		{"max count", "grep -nm 5 foo .", "rg -n -m 5 -- foo .", true},
		{"invert", "grep -vn foo .", "rg -n -v -- foo .", true},

		{"bre escapes rejected", `grep -n 'foo\(' .`, "", false},
		{"unknown flag rejected", "grep -Z foo .", "", false},
		{"perl dialect rejected", "grep -P '\\d+' .", "", false},
		{"extended dialect rejected", "grep -E 'a{2,}' .", "", false},
		{"pattern file rejected", "grep -nf pats.txt .", "", false},
		{"exclude-dir rejected", "grep -rn --exclude-dir=vendor foo .", "", false},
		{"dot pattern translates", "grep -rn .", "rg -n -- .", true},
		{"bare grep rejected", "grep", "", false},
		{"unterminated quote rejected", `grep -n "foo .`, "", false},
		{"not a grep rejected", "rg -n foo .", "", false},
		{"unknown program rejected", "ag -n foo .", "", false},
		{"compound pipe rejected", "grep foo | grep bar", "", false},
		{"compound and rejected", "grep foo && echo done", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := translate.For("rg", tt.command)
			if !tt.wantOK {
				require.False(t, ok)
				return
			}
			require.True(t, ok)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestFindToFd(t *testing.T) {
	tests := []struct {
		name    string
		command string
		want    string
		wantOK  bool
	}{
		{"name glob", "find . -name '*.go'", "fd -s -g '*.go' .", true},
		{"path constrained", "find src -name '*.go' -type f", "fd --type f -s -g '*.go' src", true},
		{"insensitive name", "find . -iname '*tmp*'", "fd -i -g '*tmp*' .", true},
		{"full path glob", "find . -path './vendor/*'", "fd -s -p -g './vendor/*' .", true},
		{"regex on path", `find . -regex '.*_test\.go'`, "fd -p --regex '.*_test\\.go' .", true},
		{"max depth", "find . -maxdepth 2 -name '*.yml'", "fd --max-depth 2 -s -g '*.yml' .", true},
		{"min depth", "find . -mindepth 1 -name '*.yml'", "fd --min-depth 1 -s -g '*.yml' .", true},
		{"symlink opt", "find -L . -name '*.md'", "fd -s -g '*.md' .", true},
		{"default path", "find -name '*.go'", "fd -s -g '*.go' .", true},

		{"boolean or rejected", "find . -name '*.go' -o -name '*.md'", "", false},
		{"exec rejected", "find . -name '*.log' -exec rm {} ;", "", false},
		{"mtime rejected", "find . -name '*.log' -mtime +7", "", false},
		{"unknown flag rejected", "find . -nogroup -name x", "", false},
		{"two globs rejected", "find . -name '*.go' -name '*.md'", "", false},
		{"missing glob arg rejected", "find . -name", "", false},
		{"not find rejected", "ls -la", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := translate.For("fd", tt.command)
			if !tt.wantOK {
				require.False(t, ok)
				return
			}
			require.True(t, ok)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestPythonToUv(t *testing.T) {
	tests := []struct {
		name    string
		command string
		want    string
		wantOK  bool
	}{
		{"plain script", "python script.py", "uv run python script.py", true},
		{"python3 with flag", "python3 -c 'print(1)'", "uv run python3 -c 'print(1)'", true},
		{"module run", "python -m pytest tests/", "uv run python -m pytest tests/", true},
		{"venv becomes uv venv", "python -m venv .venv", "uv venv .venv", true},
		{"pip install", "pip install requests", "uv pip install requests", true},
		{"pip3 install", "pip3 install -r requirements.txt", "uv pip install -r requirements.txt", true},
		{"quoted args", "python 'my script.py' --flag", "uv run python 'my script.py' --flag", true},

		{"already uv run rejected", "uv run python script.py", "", false},
		{"already uv pip rejected", "uv pip list", "", false},
		{"bare interpreter rejected", "python", "", false},
		{"unterminated quote rejected", "python 'script.py", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := translate.For("uv", tt.command)
			if !tt.wantOK {
				require.False(t, ok)
				return
			}
			require.True(t, ok)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestForUnknownTargetFails(t *testing.T) {
	_, ok := translate.For("ripgrep", "grep foo .")
	require.False(t, ok)
}
