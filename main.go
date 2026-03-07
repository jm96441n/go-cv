package main

import (
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"html/template"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"

	"golang.org/x/tools/cover"
)

// ── Types ─────────────────────────────────────────────────────────────────────

type fileStats struct {
	ImportPath   string
	DisplayName  string
	Source       string
	Coverage     float64
	TotalStmts   int
	CoveredStmts int
	Boundaries   []boundaryInfo
	IsSetMode    bool
}

type boundaryInfo struct {
	Offset int
	Start  bool
	Count  int
	Norm   float64
}

type pkgInfo struct {
	Dir        string
	ImportPath string
}

type templateData struct {
	Files      []templateFile
	IsSet      bool
	CSSClasses template.CSS
}

type templateFile struct {
	Index        int
	ImportPath   string
	DisplayName  string
	Coverage     float64
	CoveredStmts int
	TotalStmts   int
	Body         template.HTML
}

// ── Embed ─────────────────────────────────────────────────────────────────────

//go:embed template.html
var templateHTML string

// ── main ──────────────────────────────────────────────────────────────────────

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "go-cv: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	input := flag.String("input", "", "path to cover.out file (required)")
	output := flag.String("o", "coverage.html", "output HTML path")
	flag.Parse()

	if *input == "" {
		flag.Usage()
		return fmt.Errorf("-input is required")
	}

	stats, isSetMode, err := parseProfiles(*input)
	if err != nil {
		return fmt.Errorf("parsing profiles: %w", err)
	}
	if len(stats) == 0 {
		return fmt.Errorf("no coverage data found in %s", *input)
	}

	if err := generateHTML(stats, isSetMode, *output); err != nil {
		return fmt.Errorf("generating HTML: %w", err)
	}

	fmt.Printf("Coverage report written to %s\n", *output)

	abs, err := absPath(*output)
	if err != nil {
		return err
	}
	if err := openBrowser(abs); err != nil {
		fmt.Fprintf(os.Stderr, "warning: could not open browser: %v\n", err)
	}
	return nil
}

func absPath(p string) (string, error) {
	if len(p) > 0 && p[0] == '/' {
		return p, nil
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return cwd + "/" + p, nil
}

// ── Parser ────────────────────────────────────────────────────────────────────

func parseProfiles(inputPath string) ([]fileStats, bool, error) {
	profiles, err := cover.ParseProfiles(inputPath)
	if err != nil {
		return nil, false, fmt.Errorf("parsing cover profiles: %w", err)
	}
	if len(profiles) == 0 {
		return nil, false, nil
	}

	isSetMode := profiles[0].Mode == "set"

	var pkgDirs []string
	needsList := false
	for _, p := range profiles {
		if !strings.HasPrefix(p.FileName, ".") && !strings.HasPrefix(p.FileName, "/") {
			needsList = true
			pkgDirs = append(pkgDirs, path.Dir(p.FileName))
		}
	}

	seen := make(map[string]bool)
	var uniquePkgs []string
	for _, d := range pkgDirs {
		if !seen[d] {
			seen[d] = true
			uniquePkgs = append(uniquePkgs, d)
		}
	}

	pkgMap := make(map[string]pkgInfo)
	if needsList {
		pkgMap, err = listPackages(uniquePkgs)
		if err != nil {
			pkgMap, err = fallbackGoMod()
			if err != nil {
				return nil, false, fmt.Errorf("resolving package dirs: %w", err)
			}
		}
	}

	var stats []fileStats
	for _, p := range profiles {
		absFile, err := findFile(pkgMap, p.FileName)
		if err != nil {
			return nil, false, fmt.Errorf("finding file %s: %w", p.FileName, err)
		}

		src, err := os.ReadFile(absFile)
		if err != nil {
			return nil, false, fmt.Errorf("reading %s: %w", absFile, err)
		}

		boundaries := computeBoundaries(p, src, isSetMode)
		covered, total := countStmts(p)

		var cov float64
		if total > 0 {
			cov = float64(covered) / float64(total) * 100
		}

		stats = append(stats, fileStats{
			ImportPath:   p.FileName,
			DisplayName:  displayName(p.FileName),
			Source:       string(src),
			Coverage:     cov,
			TotalStmts:   total,
			CoveredStmts: covered,
			Boundaries:   boundaries,
			IsSetMode:    isSetMode,
		})
	}

	return stats, isSetMode, nil
}

func listPackages(pkgs []string) (map[string]pkgInfo, error) {
	args := append([]string{"list", "-e", "-json"}, pkgs...)
	out, err := exec.Command("go", args...).Output()
	if err != nil {
		return nil, err
	}
	result := make(map[string]pkgInfo)
	dec := json.NewDecoder(strings.NewReader(string(out)))
	for dec.More() {
		var info pkgInfo
		if err := dec.Decode(&info); err != nil {
			return nil, err
		}
		result[info.ImportPath] = info
	}
	return result, nil
}

func fallbackGoMod() (map[string]pkgInfo, error) {
	data, err := os.ReadFile("go.mod")
	if err != nil {
		return nil, err
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimSpace(line)
		if after, ok := strings.CutPrefix(line, "module "); ok {
			modulePath := strings.TrimSpace(after)
			cwd, err := os.Getwd()
			if err != nil {
				return nil, err
			}
			return map[string]pkgInfo{
				modulePath: {Dir: cwd, ImportPath: modulePath},
			}, nil
		}
	}
	return nil, fmt.Errorf("could not parse go.mod")
}

func findFile(pkgMap map[string]pkgInfo, filename string) (string, error) {
	if strings.HasPrefix(filename, ".") || strings.HasPrefix(filename, "/") {
		return filename, nil
	}
	dir := path.Dir(filename)
	base := path.Base(filename)
	if info, ok := pkgMap[dir]; ok {
		return filepath.Join(info.Dir, base), nil
	}
	for importPath, info := range pkgMap {
		if after, ok := strings.CutPrefix(dir, importPath); ok {
			rel := strings.TrimPrefix(after, "/")
			return filepath.Join(info.Dir, rel, base), nil
		}
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return filepath.Join(cwd, filename), nil
}

func displayName(filename string) string {
	parts := strings.Split(filename, "/")
	if len(parts) <= 2 {
		return filename
	}
	return strings.Join(parts[len(parts)-2:], "/")
}

func countStmts(p *cover.Profile) (covered, total int) {
	for _, b := range p.Blocks {
		total += b.NumStmt
		if b.Count > 0 {
			covered += b.NumStmt
		}
	}
	return
}

func computeBoundaries(p *cover.Profile, src []byte, isSetMode bool) []boundaryInfo {
	boundaries := p.Boundaries(src)

	var maxCount int
	if !isSetMode {
		for _, b := range boundaries {
			if b.Start && b.Count > maxCount {
				maxCount = b.Count
			}
		}
	}

	result := make([]boundaryInfo, len(boundaries))
	for i, b := range boundaries {
		var norm float64
		if isSetMode {
			if b.Count > 0 {
				norm = 1.0
			}
		} else if maxCount > 0 && b.Count > 0 {
			norm = float64(b.Count) / float64(maxCount)
		}
		result[i] = boundaryInfo{
			Offset: b.Offset,
			Start:  b.Start,
			Count:  b.Count,
			Norm:   norm,
		}
	}
	return result
}

// ── Renderer ──────────────────────────────────────────────────────────────────

func generateHTML(stats []fileStats, isSetMode bool, outputPath string) error {
	files := make([]templateFile, len(stats))
	for i, s := range stats {
		body, err := htmlGen(s.Source, s.Boundaries, isSetMode)
		if err != nil {
			return fmt.Errorf("generating HTML for %s: %w", s.ImportPath, err)
		}
		files[i] = templateFile{
			Index:        i,
			ImportPath:   s.ImportPath,
			DisplayName:  s.DisplayName,
			Coverage:     s.Coverage,
			CoveredStmts: s.CoveredStmts,
			TotalStmts:   s.TotalStmts,
			Body:         template.HTML(body),
		}
	}

	funcs := template.FuncMap{
		"covClass": func(pct float64) string {
			switch {
			case pct >= 80:
				return "pct-high"
			case pct >= 50:
				return "pct-mid"
			default:
				return "pct-low"
			}
		},
	}

	tmpl, err := template.New("coverage").Funcs(funcs).Parse(templateHTML)
	if err != nil {
		return fmt.Errorf("parsing template: %w", err)
	}

	data := templateData{
		Files:      files,
		IsSet:      isSetMode,
		CSSClasses: template.CSS(generateCSSClasses(isSetMode)),
	}

	f, err := os.Create(outputPath)
	if err != nil {
		return fmt.Errorf("creating output file: %w", err)
	}
	defer f.Close()

	if err := tmpl.Execute(f, data); err != nil {
		return fmt.Errorf("executing template: %w", err)
	}
	return nil
}

func htmlGen(src string, boundaries []boundaryInfo, isSetMode bool) (string, error) {
	type bEvent struct {
		start bool
		count int
		norm  float64
	}
	events := make(map[int][]bEvent)
	for _, b := range boundaries {
		events[b.Offset] = append(events[b.Offset], bEvent{b.Start, b.Count, b.Norm})
	}

	var sb strings.Builder
	lineNum := 1
	inSpan := false
	currentClass := ""

	sb.WriteString(`<span class="ln">`)
	fmt.Fprintf(&sb, "%d", lineNum)
	sb.WriteString(`</span><span class="lc">`)

	runes := []byte(src)
	for i := 0; i <= len(runes); i++ {
		if evts, ok := events[i]; ok {
			for _, ev := range evts {
				if ev.start {
					if inSpan {
						sb.WriteString("</span>")
					}
					currentClass = normToClass(ev.norm, ev.count, isSetMode)
					sb.WriteString(`<span class="`)
					sb.WriteString(currentClass)
					sb.WriteString(`">`)
					inSpan = true
				} else {
					if inSpan {
						sb.WriteString("</span>")
						inSpan = false
						currentClass = ""
					}
				}
			}
		}

		if i == len(runes) {
			break
		}

		ch := runes[i]
		switch ch {
		case '&':
			sb.WriteString("&amp;")
		case '<':
			sb.WriteString("&lt;")
		case '>':
			sb.WriteString("&gt;")
		case '\n':
			if inSpan {
				sb.WriteString("</span>")
			}
			sb.WriteString("</span>") // close lc
			sb.WriteString("\n")
			lineNum++
			sb.WriteString(`<span class="ln">`)
			fmt.Fprintf(&sb, "%d", lineNum)
			sb.WriteString(`</span><span class="lc">`)
			if inSpan {
				sb.WriteString(`<span class="`)
				sb.WriteString(currentClass)
				sb.WriteString(`">`)
			}
		default:
			sb.WriteByte(ch)
		}
	}

	if inSpan {
		sb.WriteString("</span>")
	}
	sb.WriteString("</span>") // close lc
	return sb.String(), nil
}

func normToClass(norm float64, count int, isSetMode bool) string {
	if isSetMode {
		if count > 0 {
			return "cov10"
		}
		return "cov0"
	}
	if count == 0 {
		return "cov0"
	}
	n := min(max(int(norm*9), 1), 9)
	return fmt.Sprintf("cov%d", n+1)
}

func generateCSSClasses(isSetMode bool) string {
	var sb strings.Builder
	sb.WriteString(".cov0 { color: #ed8796; background: rgba(237,135,150,0.10); }\n")
	sb.WriteString(".nocode { background: transparent; color: #8087a2; }\n")
	if isSetMode {
		sb.WriteString(".cov10 { color: #a6da95; background: rgba(166,218,149,0.10); }\n")
	} else {
		colors := []string{
			"#c9e0a0", "#b8d88e", "#a8cf7c", "#97c76a", "#87bf59",
			"#77b747", "#66af36", "#56a724", "#469f13", "#a6da95",
		}
		for i, c := range colors {
			alpha := 0.08 + float64(i)*0.015
			fmt.Fprintf(&sb, ".cov%d { color: %s; background: rgba(166,218,149,%.2f); }\n", i+1, c, alpha)
		}
	}
	return sb.String()
}

// ── Browser ───────────────────────────────────────────────────────────────────

func openBrowser(path string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "linux":
		cmd = exec.Command("xdg-open", path)
	case "darwin":
		cmd = exec.Command("open", path)
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", path)
	default:
		return nil
	}
	return cmd.Start()
}
