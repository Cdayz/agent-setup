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
		ID:           "no-kubectl-delete",
		Tools:        []string{"Bash"},
		CommandRegex: `\bkubectl\s+delete\s+(?:namespace|ns|pod|service|svc|deployment|deploy)\b`,
		Decision:     DecisionDeny,
		Reason:       "kubectl delete on cluster resources is blocked — tell the user what to delete and let them run it.",
	},
	{
		ID:           "no-docker-system-prune",
		Tools:        []string{"Bash"},
		CommandRegex: `\bdocker\s+system\s+prune\b`,
		Decision:     DecisionDeny,
		Reason:       "docker system prune wipes stopped containers and unused images — let the user run it themselves.",
	},
	{
		ID:           "no-dd-to-device",
		Tools:        []string{"Bash"},
		CommandRegex: `\bdd\b[^|;&]*\bof=/dev/`,
		Decision:     DecisionDeny,
		Reason:       "dd writing to a device node is blocked — this destroys filesystems and is almost never intended.",
	},
	{
		ID:           "no-mkfs",
		Tools:        []string{"Bash"},
		CommandRegex: `\bmkfs(?:\.[a-z0-9]+)?\b`,
		Decision:     DecisionDeny,
		Reason:       "mkfs formats a filesystem — block. Tell the user what needs formatting instead.",
	},
	{
		ID:           "no-aws-s3-rm-recursive",
		Tools:        []string{"Bash"},
		CommandRegex: `\baws\s+s3\s+rm\b[^|;&]*--recursive`,
		Decision:     DecisionDeny,
		Reason:       "Recursive S3 deletion is blocked — let the user confirm the prefix before running it.",
	},
	{
		ID:           "no-cloud-metadata",
		Tools:        []string{"Bash"},
		CommandRegex: `\b(?:curl|wget)\b[^|;&]*169\.254\.169\.254`,
		Decision:     DecisionDeny,
		Reason:       "Fetching the cloud metadata endpoint is blocked — it serves instance credentials.",
	},
	{
		ID:           "no-chmod-777",
		Tools:        []string{"Bash"},
		CommandRegex: `\bchmod\s+(?:-[a-zA-Z]+\s+)*777\b`,
		Decision:     DecisionDeny,
		Reason:       "chmod 777 is blocked — use specific modes instead.",
	},
	{
		ID:           "warn-terraform-destroy",
		Tools:        []string{"Bash"},
		CommandRegex: `\bterraform\s+destroy\b`,
		Decision:     DecisionAdvise,
		Reason:       "terraform destroy tears down real infrastructure — confirm the user approved it.",
	},
	{
		ID:           "warn-kill-9",
		Tools:        []string{"Bash"},
		CommandRegex: `\b(?:pkill|kill)\s+-9\b`,
		Decision:     DecisionAdvise,
		Reason:       "SIGKILL skips graceful shutdown — prefer a plain kill first unless the process is wedged.",
	},
	{
		ID:           "prefer-rg",
		Tools:        []string{"Bash"},
		CommandRegex: `(^|[^\w-])(?:e|f)?grep\b`,
		Decision:     DecisionDeny,
		Reason:       "grep is disabled: the command was rewritten with rg automatically; if this invocation could not be translated, use `rg` by hand (rg -n PATTERN DIR).",
		TranslateTo:  "rg",
	},
	{
		ID:           "prefer-fd",
		Tools:        []string{"Bash"},
		CommandRegex: `\bfind\s+[^;|]*\s-(?:name|iname|ipath|path|regex)\b`,
		Decision:     DecisionDeny,
		Reason:       "find with name/path filters is disabled: use `fd` instead (fd PATTERN, -H for hidden, -e ext for extension, --exec for -exec).",
		TranslateTo:  "fd",
	},
	{
		ID:              "prefer-uv",
		Tools:           []string{"Bash"},
		CommandRegex:    `\b(?:python3?|pip3?)\b`,
		CommandNotRegex: `^\s*uv\b`,
		Decision:        DecisionDeny,
		Reason:          "python/pip is disabled: use uv — `uv run python SCRIPT`, `uv pip install PKG` (uv manages the project venv and interpreters).",
		TranslateTo:     "uv",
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
