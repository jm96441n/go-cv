# AGENTS.md

Guidelines for AI agents working on this repository.

## Repository overview

`go-cv` is a single-package Go CLI tool (`package main`). All logic lives in two files:

- `main.go` — flags, parsing, HTML generation, browser open
- `template.html` — embedded self-contained HTML/CSS/JS report template

There are no sub-packages. Keep it that way.

## Build and test commands

```bash
# Build
go build ./...

# Run tests
go test ./...

# Run tests with coverage
go test -coverprofile=cover.out ./...
go tool cover -func=cover.out

# Vet
go vet ./...
```

Always run `go build ./...` and `go vet ./...` before considering a change complete. Both must pass with zero output.

## Code conventions

- Standard `gofmt` formatting. Do not reformat unrelated code.
- No additional dependencies. The only external import is `golang.org/x/tools/cover`. Do not add others.
- All new functions should be placed in the appropriate section of `main.go`, marked with a section comment (`// ── Section ───...`).
- `template.html` is embedded via `//go:embed`. Changes to it take effect at the next `go build` — no separate build step needed.

## Testing

- Tests live in `main_test.go` in `package main`, so they have access to all unexported functions.
- Target: 80% statement coverage. Check with `go test -coverprofile=cover.out ./... && go tool cover -func=cover.out`.
- `main`, `run`, and `openBrowser` are intentionally untested (require process execution or a browser). Do not add tests that shell out to open a browser or test `os.Exit` behaviour.
- Tests that need to change the working directory (`os.Chdir`) must restore the original with `defer os.Chdir(orig)`.
- Use `t.TempDir()` for all temporary files — it is cleaned up automatically.
- Integration tests for `parseProfiles` that use import-path style filenames must run from the module root so `go list` can resolve packages.

## Key design decisions

- **Single output file.** The HTML report is fully self-contained — no external fonts, scripts, or stylesheets. Do not add external resource references to `template.html`.
- **No innerHTML injection.** Annotated source bodies are plain strings (not `template.HTML`) that `html/template` emits as JS string literals in `SOURCE_BODIES`; `selectFile` assigns them through `innerHTML`. `htmlGen`'s escaping of `&`, `<` and `>` in source text is what makes this safe — keep it. Set other values, such as file names, as text (`textContent`), not through `innerHTML`.
- **Source path resolution.** `parseProfiles` classifies profile filenames as absolute/relative (used as-is) or import-path style (resolved via `go list -e -json`, falling back to `go.mod` parsing). This mirrors the approach used by `cmd/cover`.
- **Multi-line coverage spans.** `htmlGen` wraps each line in `<span class="lc">` and re-opens the active coverage span at the start of each new line. This is required for correct rendering — do not simplify it away.
- **Browser open is non-blocking.** `openBrowser` uses `.Start()`, not `.Run()`. The tool exits immediately without waiting.

## What not to do

- Do not split code back into sub-packages (`parser/`, `render/`, `browser/`). The flat structure is intentional.
- Do not add a web server, HTTP handler, or live-reload feature.
- Do not add flags beyond `-input` and `-o` without discussion.
- Do not add `//nolint` directives or skip `go vet` checks.

<!-- BEGIN BEADS INTEGRATION v:1 profile:minimal hash:46cd31e7 -->
## Beads Issue Tracker

This project uses **bd (beads)** for issue tracking. Run `bd prime` to see full workflow context and commands.

### Quick Reference

```bash
bd ready              # Find available work
bd show <id>          # View issue details
bd update <id> --claim  # Claim work
bd close <id>         # Complete work
```

### Rules

- Use `bd` for ALL task tracking — do NOT use TodoWrite, TaskCreate, or markdown TODO lists
- Run `bd prime` for detailed command reference and session close protocol
- Use `bd remember` for persistent knowledge — do NOT use MEMORY.md files

**Architecture in one line:** issues live in a local Dolt DB; sync uses `refs/dolt/data` on your git remote; `.beads/issues.jsonl` is a passive export. See https://github.com/gastownhall/beads/blob/main/docs/core-concepts/sync-concepts.md for details and anti-patterns.

## Agent Context Profiles

The managed Beads block is task-tracking guidance, not permission to override repository, user, or orchestrator instructions.

- **Conservative (default)**: Use `bd` for task tracking. Do not run git commits, git pushes, or Dolt remote sync unless explicitly asked. At handoff, report changed files, validation, and suggested next commands.
- **Minimal**: Keep tool instruction files as pointers to `bd prime`; use the same conservative git policy unless active instructions say otherwise.
- **Team-maintainer**: Only when the repository explicitly opts in, agents may close beads, run quality gates, commit, and push as part of session close. A current "do not commit" or "do not push" instruction still wins.

## Session Completion

This protocol applies when ending a Beads implementation workflow. It is subordinate to explicit user, repository, and orchestrator instructions.

1. **File issues for remaining work** - Create beads for anything that needs follow-up
2. **Run quality gates** (if code changed) - Tests, linters, builds
3. **Update issue status** - Close finished work, update in-progress items
4. **Handle git/sync by active profile**:
   ```bash
   # Conservative/minimal/default: report status and proposed commands; wait for approval.
   git status

   # Team-maintainer opt-in only, unless current instructions forbid it:
   git pull --rebase
   bd dolt push
   git push
   git status
   ```
5. **Hand off** - Summarize changes, validation, issue status, and any blocked sync/commit/push step

**Critical rules:**
- Explicit user or orchestrator instructions override this Beads block.
- Do not commit or push without clear authority from the active profile or the current user request.
- If a required sync or push is blocked, stop and report the exact command and error.
<!-- END BEADS INTEGRATION -->

<!-- BEGIN BEADS CODEX SETUP: generated by bd setup codex -->
## Beads Issue Tracker

Use Beads (`bd`) for durable task tracking in repositories that include it. Use the `beads` skill at `.agents/skills/beads/SKILL.md` (project install) or `~/.agents/skills/beads/SKILL.md` (global install) for Beads workflow guidance, then use the `bd` CLI for issue operations.

### Quick Reference

```bash
bd ready                # Find available work
bd show <id>            # View issue details
bd update <id> --claim  # Claim work
bd close <id>           # Complete work
bd prime                # Refresh Beads context
```

### Rules

- Use `bd` for all task tracking; do not create markdown TODO lists.
- Run `bd prime` when Beads context is missing or stale. Codex 0.129.0+ can load Beads context automatically through native hooks; use `/hooks` to inspect or toggle them.
- Keep persistent project memory in Beads via `bd remember`; do not create ad hoc memory files.

**Architecture in one line:** issues live in a local Dolt DB; sync uses `refs/dolt/data` on your git remote; `.beads/issues.jsonl` is a passive export. See https://github.com/gastownhall/beads/blob/main/docs/core-concepts/sync-concepts.md for details and anti-patterns.
<!-- END BEADS CODEX SETUP -->
