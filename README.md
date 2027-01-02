# go-cv

A better coverage viewer for Go.

`go tool cover -html` produces a single-file annotated source view with no way to navigate across files or filter by coverage percentage. `go-cv` generates a self-contained HTML report with a searchable, sortable file summary table alongside the annotated source view — all in one page, no server required.

## Features

- File summary table with coverage percentage, covered/total statement counts, and inline bar charts
- Search and filter files by name
- Sort by any column
- Click a file to view its annotated source with covered/uncovered lines highlighted
- Works offline — the output is a single self-contained HTML file

## Installation

Requires Go 1.24 or later.

```bash
go install github.com/jm96441n/go-cv@latest
```

Or build from source:

```bash
git clone https://github.com/jm96441n/go-cv
cd go-cv
go build -o go-cv .
```

### Nix

Run it without installing:

```bash
nix run github:jm96441n/go-cv -- -input cover.out
```

Or add it as an input to your own flake:

```nix
inputs.go-cv = {
  url = "github:jm96441n/go-cv";
  inputs.nixpkgs.follows = "nixpkgs";
};
```

Then add `go-cv.packages.${system}.default` to your dev shell's `packages`.

`go-cv` runs `go list` to find source files, so Go must be on your `PATH`.

When `go.sum` changes, update `vendorHash` in `flake.nix`.

## Usage

First generate a coverage profile with `go test`:

```bash
go test -coverprofile=cover.out ./...
```

Then run `go-cv`:

```bash
go-cv -input cover.out
```

This writes `coverage.html` to the current directory and opens it in your browser.

**Flags**

| Flag     | Default           | Description                        |
| -------- | ----------------- | ---------------------------------- |
| `-input` | (required)        | Path to the `cover.out` file       |
| `-o`     | `./coverage.html` | Path to write the output HTML file |

**Example with custom output path:**

```bash
go-cv -input cover.out -o /tmp/coverage.html
```
