# agents-setup

Agent harness tooling in Go. One binary, `agentctl`, provides:

- **statusline** — `<model> (<effort>) | <5h usage> <resets in> | <weekly usage> <resets in>`
- **hook pretool-use** — a pre-tool-call policy engine: teaches the model your search stack (`rg` over `grep`, `fd` over `find`, `ast-grep`/`ast-index` over fuzzy code grepping, LSP for symbol navigation) and blocks a small set of hard-safety footguns
- **quota refresh / show** — subscription usage windows for the statusline

The core is deliberately decoupled:

- **Harness-agnostic** — `internal/harness` defines `PreToolAdapter` and `StatusAdapter`; `internal/harness/claudecode` is the first wire adapter. Adding Codex/Cursor support means adding a subpackage, not touching the core.
- **Subscription-agnostic** — `internal/usage` defines `Provider`; `internal/usage/zai` is the first implementation. Claude Code sessions that natively report `rate_limits` in the statusline payload skip the provider entirely.

## Install

```sh
task install    # builds bin/agentctl and copies it to ~/.local/bin (go-task)
```

Tool expectations: `rg`, `fd`, `ast-grep` (`ast-grep`/`sg`), `ast-index` — all optional; the hook only references them in its messages.

## Status line

Wire it in `.claude/settings.json`:

```json
{
  "statusLine": {
    "type": "command",
    "command": "~/.local/bin/agentctl statusline",
    "padding": 0
  }
}
```

Output format (ANSI colored, thresholds green < 50 / yellow < 80 / red >= 80):

```
GLM-5 (high) | 5h ████████░░ 42% resets 2h0m | week ██░░░░░░░░ 12% resets 6d0h
```

Usage source selection, in order:

1. **Harness-embedded `rate_limits`** — Claude Code puts `rate_limits.five_hour` / `seven_day` (plus `effort.level`) in the statusline stdin JSON for claude.ai subscriber sessions. When present, no network call happens.
2. **Subscription provider** — otherwise `agentctl` polls the provider. The z.ai implementation calls `GET {base}/api/monitor/usage/quota/limit` with the raw token in `Authorization` (no Bearer prefix). Resolution:

   | source | value |
   |---|---|
   | `quota.base_url` in agentctl config | highest |
   | `AGENTCTL_BASE_URL` env | |
   | `ANTHROPIC_BASE_URL` env | (what Claude Code itself uses for the z.ai endpoint) |
   | fallback | `https://api.z.ai` |

   Token resolution — first non-empty wins; a configured source that fails or yields nothing falls through to the next:

   | order | source |
   |---|---|
   | 1 | `quota.token_file` in agentctl config |
   | 2 | `quota.token_command` — run via `sh -c`, stdout trimmed (mirrors the harness apiKeyHelper pattern, e.g. `~/.claude/api-key-helper.sh` printing the token from the macOS Keychain) |
   | 3 | `AGENTCTL_QUOTA_TOKEN` env |
   | 4 | `ANTHROPIC_AUTH_TOKEN` env |

   The command timeout is `quota.timeout_ms` (default 5 s).

Results are cached for 60 s (`~/.cache/agentctl/usage.json`); a failed refresh falls back to the stale cache; with no data at all the statusline still renders, with a dim hint instead of usage bars. `agentctl quota refresh` fetches and warms the cache explicitly (useful from cron/launchd if you want zero network in the statusline path).

## Hook

Wire it:

```json
{
  "hooks": {
    "PreToolUse": [
      {
        "matcher": "Bash|Grep|Edit|Write|MultiEdit|NotebookEdit",
        "hooks": [
          {
            "type": "command",
            "command": "${CLAUDE_PROJECT_DIR}/bin/agentctl hook pretool-use",
            "timeout": 10
          }
        ]
      }
    ]
  }
}
```

Behavior per matched rule: `deny` blocks the call and the reason is fed back to the model (it retries with the right tool); `advise` allows the call but injects the reason as context (delivered next to the tool result); `once` rules fire once per session.

Default rule set (`agentctl rules list` shows the effective set):

| rule | tools | decision | purpose |
|---|---|---|---|
| `no-pipe-to-shell` | Bash | deny | `curl … \| sh` — download, inspect, then run |
| `no-rm-of-root-or-home` | Bash | deny | `rm -rf /`, `rm -rf ~` |
| `no-privilege-escalation` | Bash | deny | `sudo` / `doas` — tell the user instead |
| `no-force-push` | Bash | deny | `git push --force` (not `--force-with-lease`) |
| `warn-discarding-work` | Bash | advise | `git reset --hard`, `git clean -f*`, `filter-branch/repo` |
| `prefer-rg` | Bash | deny | any `grep`/`egrep`/`fgrep` → use `rg` |
| `prefer-fd` | Bash | deny | `find … -name/-path` → use `fd` |
| `prefer-structural-search` | Grep | advise, once | use `ast-grep` / `ast-index` / LSP for structure and symbols |
| `env-file-write` | Write/Edit | advise, once | keep secrets out of env files |

Decisions are appended to `~/.cache/agentctl/audit.jsonl` (JSONL; disable with `"audit": false`).

### Tuning

Config files, earlier wins, rules override by `id`:

1. `$AGENTCTL_CONFIG`
2. `$CLAUDE_PROJECT_DIR/.claude/agentctl.json`
3. `./.claude/agentctl.json`
4. `~/.config/agentctl/config.json`

See `templates/agentctl.json`: flip `prefer-rg` to `advise` (soft mode), disable `prefer-fd`, add custom regex rules, or set `"defaults": false` for a fully custom set. Test ad hoc:

```sh
echo '{"tool_name":"Bash","tool_input":{"command":"grep -rn x ."}}' | agentctl hook pretool-use
```

## Permissions

`.claude/settings.json` ships a starter allow/ask/deny list (mirrored in `templates/settings.json`):

- **allow** — read-only tools (`Read`, `Glob`, `Grep`, `LSP`), your search stack (`rg`, `fd`, `ast-grep`, `ast-index`), safe git reads, `go build/vet/test`, `gofmt`, `staticcheck`, `jq`, scoped `make` targets
- **ask** — anything outward-facing or mutating: `git push`, `gh pr create/merge`, `curl`/`wget`, `rm`, `mv`, `ssh`, `go get/install/run`, package managers, `docker`
- **deny** — secret files (`.env*`, `*.pem`, `*.key`, `~/.ssh`, `~/.aws`, `~/.config/gcloud`, `~/.gnupg`), `sudo`/`doas`, force-push

Claude Code matching notes that shaped this list:

- deny > ask > allow, first match wins; a deny can never be carved around, and lists merge across scopes (user/project/local)
- compound Bash commands are split on `&&`/`||`/`;`/`|` — every subcommand must be allowed for an unprompted run, so `Bash(rg:*)` cannot smuggle `rg x && rm y`
- only `Read(path)` and `Edit(path)` rules participate in path checks (`Write(...)` rules do not); `/path` anchors at the settings source, `//path` is absolute, bare names match at any depth

## Sandbox

The settings include a top-level `sandbox` block (it is **not** `permissions.sandbox`): enabled, with `autoAllowBashIfSandboxed` so sandboxed commands run without prompts, and write allowances for the Go module/build caches. If a tool needs another cache path, add it to `sandbox.filesystem.allowWrite` or set `enabled: false`. Common credential locations are hidden from sandboxed commands by Claude Code itself.

## Security tooling

Layered, all open source:

| layer | tool | how |
|---|---|---|
| static analysis | `staticcheck`, `gosec`, `govulncheck` | `task lint`, `task security` |
| secrets | [gitleaks](https://github.com/gitleaks/gitleaks) | PostToolUse recipe below, or pre-commit |
| CI review | [anthropics/claude-code-security-review](https://github.com/anthropics/claude-code-security-review) | GitHub Action on PRs |
| runtime policy | this repo's PreToolUse hook + permissions + sandbox | above |

Optional gitleaks PostToolUse guard (small repos; it scans the working tree after every edit and feeds findings back to the model):

```json
{
  "hooks": {
    "PostToolUse": [
      {
        "matcher": "Write|Edit",
        "hooks": [
          {
            "type": "command",
            "command": "gitleaks detect --no-git --quiet --source \"$CLAUDE_PROJECT_DIR\" || { echo 'gitleaks: potential secret committed content detected — inspect the last edit' >&2; exit 2; }",
            "timeout": 30
          }
        ]
      }
    ]
  }
}
```

Observability: if you run [grafana/agento11y](https://github.com/grafana/agento11y), sessions/tokens/tools land in Grafana Cloud; this repo's `audit.jsonl` is the local, plain-file complement for policy decisions.

## Extending

- **New harness**: implement `harness.PreToolAdapter` + `harness.StatusAdapter` (+ optional `harness.EmbeddedUsage`) in `internal/harness/<name>`, wire it in `cmd/agentctl/main.go`.
- **New subscription**: implement `usage.Provider` in `internal/usage/<name>` (fetch windows, label them), wire it in `buildDeps`.

## Development

```sh
task build   # bin/agentctl
task test    # go test ./...
task lint    # vet + staticcheck
task security
```

Config smoke tests:

```sh
echo '{"model":{"display_name":"GLM-5"},"effort":{"level":"high"}}' | bin/agentctl statusline --no-color
echo '{"tool_name":"Bash","tool_input":{"command":"git push --force origin main"}}' | bin/agentctl hook pretool-use
bin/agentctl rules list
```

## Credits & prior art

- z.ai quota endpoint semantics: [evggzzz/cc-zaiquota](https://github.com/evggzzz/cc-zaiquota), [guyinwonder168/opencode-glm-quota](https://github.com/guyinwonder168/opencode-glm-quota)
- deny-pattern inspiration: [Dicklesworthstone/destructive_command_guard](https://github.com/Dicklesworthstone/destructive_command_guard), [kenryu42/cc-safety-net](https://github.com/kenryu42/cc-safety-net), [dwarvesf/claude-guardrails](https://github.com/dwarvesf/claude-guardrails)
- observability complement: [grafana/agento11y](https://github.com/grafana/agento11y)
- CI review: [anthropics/claude-code-security-review](https://github.com/anthropics/claude-code-security-review)
