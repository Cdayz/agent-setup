# agents-setup

Go tooling for agent harnesses. Single binary `agentctl`: statusline, pre-tool-call policy hook, subscription usage windows.

## Commands

- `task build` — build `bin/agentctl`
- `task test` / `task vet` / `task fmt` / `task lint` / `task security`
- `task install` — copy to `~/.local/bin`

## Search tooling (enforced by the PreToolUse hook in this repo)

- `rg` instead of grep, `fd` instead of `find -name`
- `ast-grep` / `ast-index` for structural and symbol search
- LSP tool for definitions, references, usages

## Layout

- `home/` — canonical agents-home content (constitution, skills); embedded into the binary by the `home` package, never the memory dir
- `internal/harness` — neutral contracts (`PreToolAdapter`, `StatusAdapter`); `internal/harness/claudecode` — wire adapter
- `internal/usage` — `Provider` contract + cache; `internal/usage/zai` — z.ai coding-plan provider
- `internal/secretstore` — OS keychain interface (macOS `security`, Linux `secret-tool`); backs `agentctl token` and `quota.token_keychain`
- `internal/secretscan` — built-in narrow secret scanner (fallback for the guard)
- `internal/translate` — grep→rg and find→fd rewrites for the `updatedInput` path
- `internal/install` — scaffolds `.claude/settings.json` into target repos (`agentctl install`)
- `internal/setup` — converges `~/.agents` wiring (skills, constitution, per-project memory) into `~/.claude` (`agentctl setup`)
- `internal/logging` — zerolog console logger (`AGENTCTL_LOG=debug`); CLI is cobra with auto-registered `completion`
- `internal/rules` — policy engine + default rule set
- `internal/app` — composition; `cmd/agentctl` — thin CLI

## Config

Rules merge order (earlier wins, rules override by id): `$AGENTCTL_CONFIG` → `$CLAUDE_PROJECT_DIR/.claude/agentctl.json` → `./.claude/agentctl.json` → user-level `~/.config/agentctl/config.json` and `~/Library/Application Support/agentctl/config.json` (both checked). Audit log: `~/.cache/agentctl/audit.jsonl`. Usage cache: `~/.cache/agentctl/usage.json` (TTL 60 s).

## Conventions

- Apply [general-code-style](home/skills/general-code-style/SKILL.md) when writing or reviewing code.
- For Go also apply [go-code-style](home/skills/go-code-style/SKILL.md), including in tests.
- Core packages must not import harness wire formats or provider implementations.
- Tasks live in `Taskfile.yml` (go-task), not a Makefile.
- Logging goes through zerolog (`internal/logging`), never `fmt` to stderr; `fmt` stays only for stdout data output.
- CLI commands are cobra commands in `cmd/agentctl/main.go`; completions come from cobra automatically.
