# Overnight backlog — agents-setup

Agreements: no NEW external deps unless already in go.mod (sandbox network is restricted); every item ships with testify tests; keep `go vet`/`go test` green (`GOCACHE/GOMODCACHE` under `$TMPDIR`, `GOPROXY=off` is fine — deps stay as they are); commit messages prepared in `.tmp-samples/commit-msg-*.txt`, the commits themselves are left for the morning (sandbox blocks `.git` writes). Never touch `~/.claude/**` or global settings. CLAUDE.md and go-style skill rules always apply.

## Items

1. [x] 2026-12-26 — prefer-rg auto-rewrite via `updatedInput`: `internal/translate` (grep→rg with canonical flag order, quote-aware splitting, conservative rejections), `Decision.RewriteCommand`, claudecode encoder, app wiring, tests
2. [x] 2026-12-26 — fd translation: `find <paths> -name/-iname/-path/-ipath/-regex GLOB` with `-type`, `-maxdepth/-mindepth` → fd (booleans, -exec, mtime/size → deny fallback); `agentctl rules test` for synthetic evaluations
3. [x] 2026-12-26 — `agentctl install [dir]` — scaffolds `.claude/settings.json` (PreToolUse + PostToolUse guard hooks and statusline pointing at the installed binary); idempotent, refuses foreign settings without `--force`, `--dry-run` supported
4. [x] 2026-12-26 — secret guard: `agentctl guard secrets` PostToolUse hook — gitleaks stdin when installed, built-in narrow scanner (`internal/secretscan`) as fallback, exit 2 + findings to the model
5. [x] 2026-12-26 — audit tooling: `agentctl audit show [-n N]` and `agentctl audit stats` over `~/.cache/agentctl/audit.jsonl`
6. [x] 2026-12-26 — `agentctl rules test --tool/--command/--file` — decision + rewrite preview without harness JSON
7. [x] 2026-12-26 — statusline extras: workdir (home-shortened), git branch + dirty count via one `git status --porcelain -b`, context-window % segment, `--cost` flag (`--no-git` to hide)
8. [x] 2026-12-26 — expanded default deny packs: kubectl delete, docker system prune, dd-to-device, mkfs, aws s3 rm --recursive, cloud metadata endpoint, chmod 777 (deny); terraform destroy, kill -9 (advise)
9. [x] 2026-12-26 — GitHub Actions CI: build + vet + test + staticcheck (`.github/workflows/ci.yml`)
10. [x] 2026-12-26 — README/CLAUDE.md refresh, `agentctl doctor` (tool/token checklist), version bump to 0.3.0

## Extra ideas (parked)

- `updatedInput` rewrite for find→fd has conservative gaps (booleans, -exec) — widen as needed
- anthropic-oauth usage provider for claude.ai sessions without embedded rate_limits
- per-project segment order config for the statusline
- Windows secret store behind the secretstore interface
