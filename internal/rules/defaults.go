package rules

import "slices"

func Defaults() []Rule {
	return slices.Clone(defaultRules)
}

var defaultRules = []Rule{
	{
		ID:           "no-pipe-to-shell",
		Tools:        []string{"Bash"},
		CommandRegex: `\b(?:curl|wget)\b[^|;&]*(?:\||&&)\s*(?:sudo\s+)?(?:ba|z|da|k|fi)?sh\b`,
		Decision:     DecisionDeny,
		Reason:       "Never pipe a downloaded script straight into a shell. Download it to a file, read what it does, then run it explicitly.",
	},
	{
		ID:           "no-rm-of-root-or-home",
		Tools:        []string{"Bash"},
		CommandRegex: `\brm\s+(?:-{1,2}[\w-]+\s+)*(?:--\s+)?["']?(?:/|~|\$HOME)(?:/\*)?["']?\s*$`,
		Decision:     DecisionDeny,
		Reason:       "rm targeting / or the home directory is blocked. Clean specific paths instead.",
	},
	{
		ID:           "no-privilege-escalation",
		Tools:        []string{"Bash"},
		CommandRegex: `\b(?:sudo|doas)\b`,
		Decision:     DecisionDeny,
		Reason:       "Privilege escalation is blocked. Tell the user which privileged command to run themselves.",
	},
	{
		ID:              "no-force-push",
		Tools:           []string{"Bash"},
		CommandRegex:    `\bgit\s+push\b[^|;&]*(?:\s--force\b|\s-f\b)`,
		CommandNotRegex: `--force-with-lease`,
		Decision:        DecisionDeny,
		Reason:          "Force-push overwrites remote history. Use `git push --force-with-lease`, and only after asking the user.",
	},
	{
		ID:           "warn-discarding-work",
		Tools:        []string{"Bash"},
		CommandRegex: `\bgit\s+(?:reset\s+--hard\b|clean\s+-[a-zA-Z]*f[a-zA-Z]*|filter-(?:branch|repo)\b)`,
		Decision:     DecisionAdvise,
		Reason:       "This command discards local changes irreversibly. Confirm the user approved losing them.",
	},
	{
		ID:           "prefer-rg",
		Tools:        []string{"Bash"},
		CommandRegex: `(^|[^\w-])(?:e|f)?grep\b`,
		Decision:     DecisionDeny,
		Reason:       "grep is disabled: use `rg` instead. It is faster, respects .gitignore, and the flags are close (rg -n PATTERN DIR).",
	},
	{
		ID:           "prefer-fd",
		Tools:        []string{"Bash"},
		CommandRegex: `\bfind\s+[^;|]*\s-(?:name|iname|ipath|path|regex)\b`,
		Decision:     DecisionDeny,
		Reason:       "find with name/path filters is disabled: use `fd` instead (fd PATTERN, -H for hidden, -e ext for extension, --exec for -exec).",
	},
	{
		ID:       "prefer-structural-search",
		Tools:    []string{"Grep"},
		Decision: DecisionAdvise,
		Once:     true,
		Reason:   "For code-structure questions prefer ast-grep (`ast-grep run -p 'PATTERN'`) or ast-index (symbol/refs/usages) over plain text search; for symbol navigation use the LSP tool (goToDefinition, findReferences, workspaceSymbol).",
	},
	{
		ID:        "env-file-write",
		Tools:     []string{"Write", "Edit", "MultiEdit", "NotebookEdit"},
		FileRegex: `(?:^|[./])\.env(?:\.[\w-]+)?$`,
		Decision:  DecisionAdvise,
		Once:      true,
		Reason:    "Writing into an env file: keep real secrets out of the repo and make sure the file is gitignored.",
	},
}
