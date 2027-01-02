package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"golang.org/x/tools/cover"
)

// ── absPath ───────────────────────────────────────────────────────────────────

func TestAbsPath_AlreadyAbsolute(t *testing.T) {
	got, err := absPath("/already/absolute.html")
	if err != nil {
		t.Fatal(err)
	}
	if got != "/already/absolute.html" {
		t.Errorf("got %q, want unchanged absolute path", got)
	}
}

func TestAbsPath_Relative(t *testing.T) {
	cwd, _ := os.Getwd()
	got, err := absPath("output.html")
	if err != nil {
		t.Fatal(err)
	}
	want := cwd + "/output.html"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// ── fallbackGoMod ─────────────────────────────────────────────────────────────

func TestFallbackGoMod_Valid(t *testing.T) {
	dir := t.TempDir()
	gomod := "module github.com/example/mymod\n\ngo 1.21\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(gomod), 0644); err != nil {
		t.Fatal(err)
	}
	orig, _ := os.Getwd()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(orig)

	result, err := fallbackGoMod()
	if err != nil {
		t.Fatal(err)
	}
	info, ok := result["github.com/example/mymod"]
	if !ok {
		t.Fatalf("expected key github.com/example/mymod, got %v", result)
	}
	if info.Dir != dir {
		t.Errorf("Dir = %q, want %q", info.Dir, dir)
	}
}

func TestFallbackGoMod_NoModuleFile(t *testing.T) {
	dir := t.TempDir()
	orig, _ := os.Getwd()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(orig)

	_, err := fallbackGoMod()
	if err == nil {
		t.Error("expected error when go.mod is missing")
	}
}

func TestFallbackGoMod_NoModuleLine(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("go 1.21\n"), 0644); err != nil {
		t.Fatal(err)
	}
	orig, _ := os.Getwd()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(orig)

	_, err := fallbackGoMod()
	if err == nil {
		t.Error("expected error when no module line present")
	}
}

// ── listPackages ──────────────────────────────────────────────────────────────

func TestListPackages_ValidPackage(t *testing.T) {
	// Use a stdlib package that's always available and fast.
	result, err := listPackages([]string{"fmt"})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := result["fmt"]; !ok {
		t.Errorf("expected 'fmt' in result, got keys: %v", func() []string {
			keys := make([]string, 0, len(result))
			for k := range result {
				keys = append(keys, k)
			}
			return keys
		}())
	}
}

func TestListPackages_InvalidPackage(t *testing.T) {
	// A non-existent package should still return (go list -e is lenient),
	// but the result just won't contain it.
	result, err := listPackages([]string{"this/package/does/not/exist"})
	if err != nil {
		t.Fatal(err) // -e flag means go list won't error on unknown packages
	}
	_ = result
}

// ── parseProfiles with import-path filenames ──────────────────────────────────

func TestParseProfiles_ImportPathStyle(t *testing.T) {
	// Build a cover.out that uses import-path style filenames (no leading / or .)
	// pointing at a real package in this module so go list can resolve it.
	// We use the current module's main package since we know it exists on disk.
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	// Write a cover.out referencing this file itself via its import path.
	coverContent := "mode: set\n" +
		"github.com/jm96441n/go-cv/main.go:67.13,69.2 1 1\n"
	dir := t.TempDir()
	coverOut := filepath.Join(dir, "cover.out")
	if err := os.WriteFile(coverOut, []byte(coverContent), 0644); err != nil {
		t.Fatal(err)
	}

	// Run from the module root so go list works.
	orig, _ := os.Getwd()
	if err := os.Chdir(cwd); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(orig)

	stats, _, err := parseProfiles(coverOut)
	if err != nil {
		t.Fatal(err)
	}
	if len(stats) != 1 {
		t.Fatalf("expected 1 stat, got %d", len(stats))
	}
	if stats[0].ImportPath != "github.com/jm96441n/go-cv/main.go" {
		t.Errorf("unexpected ImportPath: %q", stats[0].ImportPath)
	}
}

func TestParseProfiles_ResolutionErrors(t *testing.T) {
	const pkg = "example.invalid/mod/pkg"
	dir := t.TempDir()
	coverOut := filepath.Join(dir, "cover.out")
	if err := os.WriteFile(coverOut, []byte("mode: set\n"+pkg+"/big.go:1.1,2.2 1 1\n"), 0644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir) // no go.mod here

	t.Run("empty Dir", func(t *testing.T) {
		_, _, err := parseProfiles(coverOut)
		if err == nil || !strings.Contains(err.Error(), "cannot locate package "+pkg+": run go-cv from inside its module") {
			t.Errorf("error should name the package and the fix, got: %v", err)
		}
		if err == nil || !strings.Contains(err.Error(), "no required module") {
			t.Errorf("error should include go list's reason, got: %v", err)
		}
	})
	t.Run("go not on PATH", func(t *testing.T) {
		t.Setenv("PATH", "")
		_, _, err := parseProfiles(coverOut)
		if !errors.Is(err, exec.ErrNotFound) {
			t.Errorf("error should include the go list failure, got: %v", err)
		}
	})
}

func TestParseProfiles_InvalidFile(t *testing.T) {
	_, _, err := parseProfiles("/nonexistent/cover.out")
	if err == nil {
		t.Error("expected error for nonexistent file")
	}
}

// ── displayName ───────────────────────────────────────────────────────────────

func TestDisplayName(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"foo.go", "foo.go"},
		{"pkg/foo.go", "pkg/foo.go"},
		{"github.com/user/repo/pkg/foo.go", "pkg/foo.go"},
		{"github.com/user/repo/internal/sub/bar.go", "sub/bar.go"},
		{"a/b/c/d/e.go", "d/e.go"},
	}
	for _, tt := range tests {
		got := displayName(tt.input)
		if got != tt.want {
			t.Errorf("displayName(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

// ── countStmts ────────────────────────────────────────────────────────────────

func TestCountStmts(t *testing.T) {
	tests := []struct {
		name        string
		blocks      []cover.ProfileBlock
		wantCovered int
		wantTotal   int
	}{
		{
			name:        "all covered",
			blocks:      []cover.ProfileBlock{{Count: 1, NumStmt: 3}, {Count: 5, NumStmt: 2}},
			wantCovered: 5, wantTotal: 5,
		},
		{
			name:        "none covered",
			blocks:      []cover.ProfileBlock{{Count: 0, NumStmt: 4}, {Count: 0, NumStmt: 1}},
			wantCovered: 0, wantTotal: 5,
		},
		{
			name:        "mixed",
			blocks:      []cover.ProfileBlock{{Count: 0, NumStmt: 2}, {Count: 3, NumStmt: 4}, {Count: 0, NumStmt: 1}},
			wantCovered: 4, wantTotal: 7,
		},
		{
			name:        "empty",
			blocks:      nil,
			wantCovered: 0, wantTotal: 0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &cover.Profile{Blocks: tt.blocks}
			got, total := countStmts(p)
			if got != tt.wantCovered {
				t.Errorf("covered: got %d, want %d", got, tt.wantCovered)
			}
			if total != tt.wantTotal {
				t.Errorf("total: got %d, want %d", total, tt.wantTotal)
			}
		})
	}
}

// ── findFile ──────────────────────────────────────────────────────────────────

func TestFindFile_AbsoluteAndRelative(t *testing.T) {
	pkgMap := map[string]pkgInfo{}

	got, err := findFile(pkgMap, "/abs/path/foo.go")
	if err != nil || got != "/abs/path/foo.go" {
		t.Errorf("absolute: got %q %v", got, err)
	}

	got, err = findFile(pkgMap, "./rel/foo.go")
	if err != nil || got != "./rel/foo.go" {
		t.Errorf("relative: got %q %v", got, err)
	}
}

func TestFindFile_ExactImportPath(t *testing.T) {
	pkgMap := map[string]pkgInfo{
		"github.com/user/repo/pkg": {Dir: "/home/user/repo/pkg", ImportPath: "github.com/user/repo/pkg"},
	}
	got, err := findFile(pkgMap, "github.com/user/repo/pkg/foo.go")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join("/home/user/repo/pkg", "foo.go")
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestFindFile_CWDFallback(t *testing.T) {
	// No matching entry in pkgMap — falls back to filepath.Join(cwd, filename).
	pkgMap := map[string]pkgInfo{
		"github.com/other/repo": {Dir: "/other/repo", ImportPath: "github.com/other/repo"},
	}
	cwd, _ := os.Getwd()
	got, err := findFile(pkgMap, "github.com/user/repo/foo.go")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(cwd, "github.com/user/repo/foo.go")
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestFindFile_PrefixFallback(t *testing.T) {
	pkgMap := map[string]pkgInfo{
		"github.com/user/repo": {Dir: "/home/user/repo", ImportPath: "github.com/user/repo"},
	}
	got, err := findFile(pkgMap, "github.com/user/repo/sub/foo.go")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join("/home/user/repo", "sub", "foo.go")
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// ── parseProfiles integration ─────────────────────────────────────────────────

func writeCoverOut(t *testing.T, mode string, blocks string) string {
	t.Helper()
	dir := t.TempDir()
	srcDir := filepath.Join(dir, "mypkg")
	if err := os.MkdirAll(srcDir, 0755); err != nil {
		t.Fatal(err)
	}
	src := "package mypkg\n\nfunc Add(a, b int) int {\n\treturn a + b\n}\n"
	if err := os.WriteFile(filepath.Join(srcDir, "add.go"), []byte(src), 0644); err != nil {
		t.Fatal(err)
	}
	absSrc := filepath.Join(srcDir, "add.go")
	coverContent := "mode: " + mode + "\n" + absSrc + ":" + blocks + "\n"
	coverOut := filepath.Join(dir, "cover.out")
	if err := os.WriteFile(coverOut, []byte(coverContent), 0644); err != nil {
		t.Fatal(err)
	}
	return coverOut
}

func TestParseProfiles_SetMode_AllCovered(t *testing.T) {
	coverOut := writeCoverOut(t, "set", "4.2,4.16 1 1")
	stats, isSet, err := parseProfiles(coverOut)
	if err != nil {
		t.Fatal(err)
	}
	if !isSet {
		t.Error("expected isSetMode=true")
	}
	if len(stats) != 1 {
		t.Fatalf("expected 1 file, got %d", len(stats))
	}
	s := stats[0]
	if s.TotalStmts != 1 {
		t.Errorf("TotalStmts = %d, want 1", s.TotalStmts)
	}
	if s.CoveredStmts != 1 {
		t.Errorf("CoveredStmts = %d, want 1", s.CoveredStmts)
	}
	if s.Coverage != 100.0 {
		t.Errorf("Coverage = %v, want 100.0", s.Coverage)
	}
}

func TestParseProfiles_SetMode_NoCoverage(t *testing.T) {
	coverOut := writeCoverOut(t, "set", "4.2,4.16 1 0")
	stats, isSet, err := parseProfiles(coverOut)
	if err != nil {
		t.Fatal(err)
	}
	if !isSet {
		t.Error("expected isSetMode=true")
	}
	s := stats[0]
	if s.CoveredStmts != 0 {
		t.Errorf("CoveredStmts = %d, want 0", s.CoveredStmts)
	}
	if s.Coverage != 0.0 {
		t.Errorf("Coverage = %v, want 0.0", s.Coverage)
	}
}

func TestParseProfiles_CountMode(t *testing.T) {
	coverOut := writeCoverOut(t, "count", "4.2,4.16 1 7")
	stats, isSet, err := parseProfiles(coverOut)
	if err != nil {
		t.Fatal(err)
	}
	if isSet {
		t.Error("expected isSetMode=false for count mode")
	}
	s := stats[0]
	if s.CoveredStmts != 1 {
		t.Errorf("CoveredStmts = %d, want 1", s.CoveredStmts)
	}
	var found bool
	for _, b := range s.Boundaries {
		if b.Start && b.Count == 7 {
			found = true
			if b.Norm != 1.0 {
				t.Errorf("Norm = %v, want 1.0", b.Norm)
			}
		}
	}
	if !found {
		t.Error("did not find boundary with count=7")
	}
}

// One hot loop must not flatten every other count into the lowest class.
func TestCountModes_HotLoopKeepsMidCountsDistinct(t *testing.T) {
	for _, mode := range []string{"count", "atomic"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			srcPath := filepath.Join(dir, "p.go")
			src := "package p\n\nfunc F() {\n\tonce()\n\tmid()\n\thot()\n\tnever()\n}\n"
			if err := os.WriteFile(srcPath, []byte(src), 0644); err != nil {
				t.Fatal(err)
			}
			coverOut := filepath.Join(dir, "cover.out")
			profile := fmt.Sprintf("mode: %[1]s\n%[2]s:4.2,4.8 1 1\n%[2]s:5.2,5.7 1 5000\n%[2]s:6.2,6.7 1 10000000\n%[2]s:7.2,7.9 1 0\n", mode, srcPath)
			if err := os.WriteFile(coverOut, []byte(profile), 0644); err != nil {
				t.Fatal(err)
			}
			stats, isSet, err := parseProfiles(coverOut)
			if err != nil {
				t.Fatal(err)
			}
			out, err := htmlGen(stats[0].Source, stats[0].Boundaries, isSet)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{
				`<span class="cov2">once()</span>`,
				`<span class="cov5">mid()</span>`,
				`<span class="cov10">hot()</span>`,
				`<span class="cov0">never()</span>`,
			} {
				if !strings.Contains(out, want) {
					t.Errorf("missing %s in:\n%s", want, out)
				}
			}
		})
	}
}

func TestParseProfiles_EmptyFile(t *testing.T) {
	dir := t.TempDir()
	coverOut := filepath.Join(dir, "cover.out")
	if err := os.WriteFile(coverOut, []byte("mode: set\n"), 0644); err != nil {
		t.Fatal(err)
	}
	stats, _, err := parseProfiles(coverOut)
	if err != nil {
		t.Fatal(err)
	}
	if len(stats) != 0 {
		t.Errorf("expected 0 stats, got %d", len(stats))
	}
}

// ── normToClass ───────────────────────────────────────────────────────────────

func TestNormToClass_SetMode(t *testing.T) {
	tests := []struct {
		count int
		want  string
	}{
		{0, "cov0"},
		{1, "cov10"},
		{100, "cov10"},
	}
	for _, tt := range tests {
		got := normToClass(0, tt.count, true)
		if got != tt.want {
			t.Errorf("set mode count=%d: got %q, want %q", tt.count, got, tt.want)
		}
	}
}

func TestNormToClass_CountMode(t *testing.T) {
	// normToClass: n = int(norm*9), clamp to [1,9], return cov(n+1)
	tests := []struct {
		norm  float64
		count int
		want  string
	}{
		{0.0, 0, "cov0"},   // uncovered (count=0)
		{0.01, 1, "cov2"},  // int(0.01*9)=0 → clamp to 1 → cov2
		{0.111, 1, "cov2"}, // int(0.111*9)=int(0.999)=0 → clamp to 1 → cov2
		{0.5, 5, "cov5"},   // int(0.5*9)=int(4.5)=4 → cov5
		{1.0, 10, "cov10"}, // int(1.0*9)=9 → cov10
	}
	for _, tt := range tests {
		got := normToClass(tt.norm, tt.count, false)
		if got != tt.want {
			t.Errorf("count mode norm=%v count=%d: got %q, want %q", tt.norm, tt.count, got, tt.want)
		}
	}
}

// ── generateCSSClasses ────────────────────────────────────────────────────────

func TestGenerateCSSClasses_SetMode(t *testing.T) {
	css := generateCSSClasses(true)
	if !strings.Contains(css, ".cov0") {
		t.Error("missing .cov0")
	}
	if !strings.Contains(css, ".cov10") {
		t.Error("missing .cov10 in set mode")
	}
	if strings.Contains(css, ".cov1 ") {
		t.Error("set mode should not have .cov1 gradient class")
	}
}

func TestGenerateCSSClasses_CountMode(t *testing.T) {
	css := generateCSSClasses(false)
	for i := 0; i <= 10; i++ {
		cls := fmt.Sprintf(".cov%d", i)
		if !strings.Contains(css, cls) {
			t.Errorf("missing %s in count mode CSS", cls)
		}
	}
}

// ── htmlGen ───────────────────────────────────────────────────────────────────

func TestHtmlGen_NoSource(t *testing.T) {
	out, err := htmlGen("", nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `class="ln"`) {
		t.Error("expected at least one line number span")
	}
}

func TestHtmlGen_HTMLEscaping(t *testing.T) {
	src := "package p\n\nvar x = a < b && c > d && e&f\n"
	out, err := htmlGen(src, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "<b") {
		t.Error("unescaped < in output")
	}
	if strings.Contains(out, ">d") {
		t.Error("unescaped > in output")
	}
	if !strings.Contains(out, "&lt;") {
		t.Error("missing &lt;")
	}
	if !strings.Contains(out, "&gt;") {
		t.Error("missing &gt;")
	}
	if !strings.Contains(out, "&amp;") {
		t.Error("missing &amp;")
	}
}

func TestHtmlGen_LineNumbers(t *testing.T) {
	src := "line1\nline2\nline3\n"
	out, err := htmlGen(src, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"1", "2", "3"} {
		if !strings.Contains(out, `<span class="ln">`+n+`</span>`) {
			t.Errorf("missing line number %s", n)
		}
	}
}

func TestHtmlGen_CoverageSpans(t *testing.T) {
	src := "package p\n\nfunc F() int { return 1 }\n"
	boundaries := []cover.Boundary{
		{Offset: 12, Start: true, Count: 1, Norm: 1.0},
		{Offset: len(src) - 1, Start: false, Count: 0, Norm: 0},
	}
	out, err := htmlGen(src, boundaries, true)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `class="cov10"`) {
		t.Error("expected cov10 span for covered code in set mode")
	}
}

func TestHtmlGen_MultiLineSpanContinues(t *testing.T) {
	src := "package p\n\nfunc F() {\n\tx := 1\n\t_ = x\n}\n"
	start := strings.Index(src, "func")
	end := strings.LastIndex(src, "}") + 1
	boundaries := []cover.Boundary{
		{Offset: start, Start: true, Count: 1, Norm: 1.0},
		{Offset: end, Start: false, Count: 0, Norm: 0},
	}
	out, err := htmlGen(src, boundaries, true)
	if err != nil {
		t.Fatal(err)
	}
	count := strings.Count(out, `class="cov10"`)
	if count < 4 {
		t.Errorf("expected cov10 span on each covered line, got %d occurrences", count)
	}
}

func TestHtmlGen_UncoveredSpan(t *testing.T) {
	src := "package p\n\nfunc F() int { return 1 }\n"
	boundaries := []cover.Boundary{
		{Offset: 12, Start: true, Count: 0, Norm: 0.0},
		{Offset: len(src) - 1, Start: false, Count: 0, Norm: 0},
	}
	out, err := htmlGen(src, boundaries, false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `class="cov0"`) {
		t.Error("expected cov0 span for uncovered code")
	}
}

// ── generateHTML integration ──────────────────────────────────────────────────

// assertSourceBody checks that the SOURCE_BODIES entry for file idx evaluates to
// the htmlGen output for fs. The emitted JS string literal is also valid JSON.
func assertSourceBody(t *testing.T, html string, idx int, fs fileStats, isSetMode bool) {
	t.Helper()
	want, err := htmlGen(fs.Source, fs.Boundaries, isSetMode)
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(fmt.Sprintf(`d\[\s*%d\s*\] = (".*");`, idx))
	m := re.FindStringSubmatch(html)
	if m == nil {
		t.Fatalf("SOURCE_BODIES[%d]: entry not found", idx)
	}
	var got string
	if err := json.Unmarshal([]byte(m[1]), &got); err != nil {
		t.Fatalf("SOURCE_BODIES[%d]: decoding %s: %v", idx, m[1], err)
	}
	if got != want {
		t.Errorf("SOURCE_BODIES[%d]:\n got %q\nwant %q", idx, got, want)
	}
}

func TestGenerateHTML_WritesFile(t *testing.T) {
	stats := []fileStats{
		{
			ImportPath:   "github.com/user/repo/pkg/foo.go",
			DisplayName:  "pkg/foo.go",
			Source:       "package pkg\n\nfunc F() string { return `</script>` + \"a\\\\b'&\" }\n",
			Boundaries:   []cover.Boundary{{Offset: 29, Start: true, Count: 1, Norm: 1}, {Offset: 61, Start: false}},
			Coverage:     75.0,
			TotalStmts:   4,
			CoveredStmts: 3,
		},
	}
	out := filepath.Join(t.TempDir(), "coverage.html")
	if err := generateHTML(stats, true, out); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	html := string(data)
	checks := []struct {
		desc    string
		present bool
		needle  string
	}{
		{"file import path", true, "github.com/user/repo/pkg/foo.go"},
		{"file name button", true, `<button type="button">pkg/foo.go</button></td>`},
		{"name header button", true, `<th data-col="name"><button type="button">File</button></th>`},
		{"coverage header button", true, `<th data-col="cov"><button type="button">Coverage</button></th>`},
		{"covered header button", true, `<th data-col="covered"><button type="button">Covered</button></th>`},
		{"total header button", true, `<th data-col="total"><button type="button">Total</button></th>`},
		{"coverage percent", true, "75.0%"},
		{"covered stmts", true, ">3<"},
		{"total stmts", true, ">4<"},
		{"pct-mid class (75%)", true, "pct-mid"},
		{"no external resources", false, "https://"},
	}
	for _, c := range checks {
		has := strings.Contains(html, c.needle)
		if c.present && !has {
			t.Errorf("%s: expected %q in output", c.desc, c.needle)
		}
		if !c.present && has {
			t.Errorf("%s: unexpected %q in output", c.desc, c.needle)
		}
	}
	assertSourceBody(t, html, 0, stats[0], true)
}

func TestGenerateHTML_MultipleFiles(t *testing.T) {
	stats := []fileStats{
		{ImportPath: "a/a.go", DisplayName: "a/a.go", Source: "package a\n", Coverage: 100.0, TotalStmts: 1, CoveredStmts: 1},
		{ImportPath: "b/b.go", DisplayName: "b/b.go", Source: "package b\n", Coverage: 0.0, TotalStmts: 2, CoveredStmts: 0},
	}
	out := filepath.Join(t.TempDir(), "cov.html")
	if err := generateHTML(stats, false, out); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(out)
	html := string(data)
	assertSourceBody(t, html, 0, stats[0], false)
	assertSourceBody(t, html, 1, stats[1], false)
	if !strings.Contains(html, "pct-high") {
		t.Error("expected pct-high for 100% file")
	}
	if !strings.Contains(html, "pct-low") {
		t.Error("expected pct-low for 0% file")
	}
}

func TestGenerateHTML_BadOutputPath(t *testing.T) {
	stats := []fileStats{{ImportPath: "a.go", Source: "package a\n"}}
	if err := generateHTML(stats, false, "/nonexistent/dir/output.html"); err == nil {
		t.Error("expected error for bad output path")
	}
}

// Runs the template's updateSummary in node against stub rows.
func TestTemplate_SummaryWeightsByStatements(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	_, rest, ok := strings.Cut(templateHTML, "function updateSummary() {")
	if !ok {
		t.Fatal("updateSummary not found in template")
	}
	body, _, ok := strings.Cut(rest, "// ── Search")
	if !ok {
		t.Fatal("end of updateSummary not found in template")
	}

	tests := []struct {
		name, rows, want string
	}{
		{"weighted by statements", `[[2, 101], [5, 5]]`, "6.6%"},
		{"hidden rows excluded", `[[2, 101], [5, 5, true]]`, "2.0%"},
		{"zero statements", `[[0, 0]]`, "0.0%"},
		{"no visible rows", `[[5, 5, true]]`, "0.0%"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			script := `
var summary = {};
var rows = ` + tt.rows + `.map(function(r) {
  return { dataset: { covered: String(r[0]), total: String(r[1]) },
           classList: { contains: function() { return !!r[2]; } } };
});
var document = {
  querySelectorAll: function() { return rows; },
  getElementById: function() { return summary; }
};
function updateSummary() {` + body + `
updateSummary();
console.log(summary.innerHTML);`
			out, err := exec.Command(node, "-e", script).CombinedOutput()
			if err != nil {
				t.Fatalf("node: %v\n%s", err, out)
			}
			if want := "<strong>" + tt.want + "</strong> total "; !strings.HasPrefix(string(out), want) {
				t.Errorf("got %q, want prefix %q", out, want)
			}
		})
	}
}

// Runs the template's selectFile in node against stub elements.
func TestTemplate_SourceTitleTreatsNameAsText(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	_, rest, ok := strings.Cut(templateHTML, "window.selectFile = ")
	if !ok {
		t.Fatal("selectFile not found in template")
	}
	fn, _, ok := strings.Cut(rest, "// ── Hash restore")
	if !ok {
		t.Fatal("end of selectFile not found in template")
	}

	script := `
var name = '<img src=x onerror=alert(1)>.go';
function element() {
  return {
    classList: { add: function() {} },
    replaceChildren: function() { this.children = Array.from(arguments); }
  };
}
var elements = {};
var row = element();
row.dataset = { name: name, cov: '75.0000' };
var document = {
  querySelector: function() { return row; },
  getElementById: function(id) { return elements[id] = elements[id] || element(); },
  createElement: element
};
var history = { replaceState: function() {} };
var SOURCE_BODIES = {};
var currentIdx = -1;
var selectFile = ` + fn + `
selectFile(0);
var title = elements['source-title'];
var assert = require('assert');
assert.strictEqual(title.innerHTML, undefined);
assert.strictEqual(title.children[0].textContent, name);
assert.strictEqual(title.children[1], ' \u00a0·\u00a0 75.0% coverage');`
	if out, err := exec.Command(node, "-e", script).CombinedOutput(); err != nil {
		t.Fatalf("node: %v\n%s", err, out)
	}
}

// Saves a selection with the template's selectFile, then restores it in node
// against a report whose files have different indexes.
func TestTemplate_HashRestoresFileByName(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	_, rest, ok := strings.Cut(templateHTML, "window.selectFile = ")
	if !ok {
		t.Fatal("selectFile not found in template")
	}
	fns, _, ok := strings.Cut(rest, "// ── Sidebar collapse")
	if !ok {
		t.Fatal("end of restoreHash not found in template")
	}

	script := `
var assert = require('assert');
var rows, active;
var location = { hash: '' };
var history = { replaceState: function(s, t, url) { location.hash = url; } };
var SOURCE_BODIES = {};
var currentIdx;
function element() {
  return { classList: { add: function() {}, remove: function() {} }, replaceChildren: function() {} };
}
var document = {
  querySelector: function(sel) {
    return rows.find(function(r) { return sel === '[data-idx="' + r.dataset.idx + '"]'; }) || null;
  },
  querySelectorAll: function() { return rows; },
  getElementById: element,
  createElement: element
};
function load(names) {
  active = null;
  currentIdx = -1;
  rows = names.map(function(name, i) {
    return {
      dataset: { idx: String(i), name: name, cov: '75.0000' },
      classList: { add: function() { active = name; }, remove: function() { active = null; } },
      scrollIntoView: function() {}
    };
  });
}
var selectFile = ` + fns + `
var names = ['example.com/m/b.go', "example.com/m/it's 100% #1&\"x\"[é].go"];
names.forEach(function(name, i) {
  load(names);
  selectFile(i);
  load(['example.com/m/a.go'].concat(names));
  restoreHash();
  assert.strictEqual(active, name);
});
['', '#file=', '#file=%', '#file=%E0%A4%A', '#file=gone.go', '#file-1'].forEach(function(hash) {
  load(names);
  location.hash = hash;
  restoreHash();
  assert.strictEqual(currentIdx, -1, hash);
  assert.strictEqual(location.hash, hash);
});`
	if out, err := exec.Command(node, "-e", script).CombinedOutput(); err != nil {
		t.Fatalf("node: %v\n%s", err, out)
	}
}
