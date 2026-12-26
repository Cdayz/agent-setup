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

- `internal/harness` — neutral contracts (`PreToolAdapter`, `StatusAdapter`); `internal/harness/claudecode` — wire adapter
- `internal/usage` — `Provider` contract + cache; `internal/usage/zai` — z.ai coding-plan provider
- `internal/rules` — policy engine + default rule set
- `internal/app` — composition; `cmd/agentctl` — thin CLI

## Config

Rules merge order (earlier wins, rules override by id): `$AGENTCTL_CONFIG` → `$CLAUDE_PROJECT_DIR/.claude/agentctl.json` → `./.claude/agentctl.json` → `~/.config/agentctl/config.json`. Audit log: `~/.cache/agentctl/audit.jsonl`. Usage cache: `~/.cache/agentctl/usage.json` (TTL 60 s).

## Conventions

- Follow the `go-style` skill for all Go code; tests use testify.
- Core packages must not import harness wire formats or provider implementations.
- Tasks live in `Taskfile.yml` (go-task), not a Makefile.
