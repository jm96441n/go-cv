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
- **No innerHTML injection.** Annotated source bodies are passed to the template as `template.HTML` (already escaped by `htmlGen`). Do not change this to use JavaScript `innerHTML` assignment.
- **Source path resolution.** `parseProfiles` classifies profile filenames as absolute/relative (used as-is) or import-path style (resolved via `go list -e -json`, falling back to `go.mod` parsing). This mirrors the approach used by `cmd/cover`.
- **Multi-line coverage spans.** `htmlGen` wraps each line in `<span class="lc">` and re-opens the active coverage span at the start of each new line. This is required for correct rendering — do not simplify it away.
- **Browser open is non-blocking.** `openBrowser` uses `.Start()`, not `.Run()`. The tool exits immediately without waiting.

## What not to do

- Do not split code back into sub-packages (`parser/`, `render/`, `browser/`). The flat structure is intentional.
- Do not add a web server, HTTP handler, or live-reload feature.
- Do not add flags beyond `-input` and `-o` without discussion.
- Do not add `//nolint` directives or skip `go vet` checks.
