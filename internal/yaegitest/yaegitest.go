// Package yaegitest runs probe packages in Yaegi v2, so the tests of this module prove its packages interpreted, as Traefik
// runs a plugin. It runs the yaegi command named by YAEGI_BIN instead of importing Yaegi: that keeps this module without
// dependencies and on its own Go version.
package yaegitest

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	// binEnv names the yaegi v2 command. Without it every interpreted test and benchmark is skipped.
	binEnv = "YAEGI_BIN"
	// modulePath is this module, vendored into the interpreted program as a plugin vendors it.
	modulePath = "github.com/david-garcia-garcia/traefik-middleware-utilities"
	// stepTimeout ends a program that hangs, before the go test timeout hides which one it was.
	stepTimeout = time.Minute
	// resultPrefix marks a result among whatever else the probe writes to stdout.
	resultPrefix = "yaegitest-result:"
)

var packageClause = regexp.MustCompile(`(?m)^package (\w+)`)

// Eval interprets expr, a call that returns a string, with the probe packages in sources. Each source is one file; files with
// the same package clause are one package, imported by that name.
func Eval(tb testing.TB, expr string, sources ...string) string {
	tb.Helper()
	return Start(tb, []string{expr}, sources...).Next()
}

// Program is one running interpreted program, which keeps its state from one expression to the next.
type Program struct {
	tb      testing.TB
	stdin   *bufio.Writer
	results chan string
	exprs   []string
	next    int
}

// Start loads the probe packages in sources and stops before the first of exprs.
func Start(tb testing.TB, exprs []string, sources ...string) *Program {
	tb.Helper()
	bin := os.Getenv(binEnv)
	if bin == "" {
		tb.Skipf("%s is not set: go install github.com/traefik/yaegi/v2/cmd/yaegi, then set it to that command", binEnv)
	}
	dir := tb.TempDir()
	writeProgram(tb, dir, exprs, sources)

	// The AOT standard library and its plugin restrictions, as Traefik loads a plugin without useUnsafe.
	cmd := exec.Command(bin, "-aot", "-restrictedstd", ".") //nolint:gosec // G204: the command the developer named
	cmd.Dir = dir
	stdin, err := cmd.StdinPipe()
	if err != nil {
		tb.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		tb.Fatal(err)
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		tb.Fatalf("start %s: %v", bin, err)
	}

	program := &Program{tb: tb, stdin: bufio.NewWriter(stdin), results: make(chan string), exprs: exprs}
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		defer close(program.results)
		lines := bufio.NewScanner(stdout)
		for lines.Scan() {
			if quoted, ok := strings.CutPrefix(lines.Text(), resultPrefix); ok {
				result, err := strconv.Unquote(quoted)
				if err != nil {
					result = "unquote " + quoted + ": " + err.Error()
				}
				program.results <- result
			}
		}
	}()
	tb.Cleanup(func() {
		_ = stdin.Close()
		_ = cmd.Process.Kill()
		for range program.results { //nolint:revive // drain so the reader ends
		}
		<-ended
		_ = cmd.Wait()
		if tb.Failed() && stderr.Len() > 0 {
			tb.Logf("yaegi stderr:\n%s", stderr.String())
		}
	})
	return program
}

// Next runs the next expression and returns its result.
func (p *Program) Next() string {
	p.tb.Helper()
	expr := p.exprs[p.next]
	p.next++
	_, _ = p.stdin.WriteString("\n")
	_ = p.stdin.Flush()
	timer := time.NewTimer(stepTimeout)
	defer timer.Stop()
	select {
	case result, ok := <-p.results:
		if !ok {
			p.tb.Fatalf("the interpreted program ended in %s", expr)
		}
		return result
	case <-timer.C:
		p.tb.Fatalf("%s did not return in %v", expr, stepTimeout)
	}
	return ""
}

// Bench runs setup once (empty for none), then loop, a call with a %d verb for the count, until it takes long enough to time,
// and reports ns/op. The program times itself: b.N would time the start of the interpreter. roundTrips, when not nil, is the
// running total of Redis round trips, reported per operation of loop.
func Bench(b *testing.B, roundTrips func() int64, setup, loop string, sources ...string) {
	b.Helper()
	if setup == "" {
		setup = `"ok"`
	}
	pkg, _, _ := strings.Cut(loop, ".")
	timer := "package " + pkg + `

import (
	"strconv"
	"time"
)

// TimeForBench doubles count until loop takes 300ms and returns the nanoseconds of one operation, and all the operations run.
func TimeForBench(loop func(count int) string) string {
	total := 0
	for count := 1; ; count *= 2 {
		total += count
		start := time.Now()
		if got := loop(count); got != "ok" {
			return got
		}
		if elapsed := time.Since(start); elapsed > 300*time.Millisecond {
			return strconv.FormatFloat(float64(elapsed.Nanoseconds())/float64(count), 'f', 1, 64) + " " + strconv.Itoa(total)
		}
	}
}
`
	timed := fmt.Sprintf("%s.TimeForBench(func(count int) string { return %s })", pkg, strings.Replace(loop, "%d", "count", 1))
	program := Start(b, []string{setup, timed}, append(sources, timer)...)
	if got := program.Next(); got != "ok" {
		b.Fatalf("setup = %q, want ok", got)
	}
	var before int64
	if roundTrips != nil {
		before = roundTrips()
	}
	got := program.Next()
	var perOp float64
	var total int64
	if _, err := fmt.Sscanf(got, "%f %d", &perOp, &total); err != nil {
		b.Fatalf("loop = %q, want ok", got)
	}
	b.ReportMetric(perOp, "ns/op")
	if roundTrips != nil {
		b.ReportMetric(float64(roundTrips()-before)/float64(total), "redis-roundtrips/op")
	}
}

// writeProgram writes a main package that prints the result of each expression, its probe packages, and a vendor directory with
// this module.
func writeProgram(tb testing.TB, dir string, exprs, sources []string) {
	tb.Helper()
	files := map[string]string{
		"go.mod":             "module probe\n\ngo 1.21\n\nrequire " + modulePath + " v0.0.0\n",
		"vendor/modules.txt": "# " + modulePath + " v0.0.0\n## explicit; go 1.21\n",
	}
	imports := map[string]bool{}
	for i, source := range sources {
		clause := packageClause.FindStringSubmatch(source)
		if clause == nil {
			tb.Fatalf("probe source %d has no package clause", i)
		}
		imports[clause[1]] = true
		files[fmt.Sprintf("%s/source%d.go", clause[1], i)] = source
	}
	var program strings.Builder
	program.WriteString("package main\n\nimport (\n\t\"bufio\"\n\t\"fmt\"\n\t\"os\"\n\n")
	for pkg := range imports {
		fmt.Fprintf(&program, "\t\"probe/%s\"\n", pkg)
	}
	program.WriteString(")\n\nfunc main() {\n\tsteps := bufio.NewScanner(os.Stdin)\n")
	for _, expr := range exprs {
		fmt.Fprintf(&program, "\tif !steps.Scan() {\n\t\treturn\n\t}\n\tfmt.Printf(\"\\n%s%%q\\n\", %s)\n", resultPrefix, expr)
	}
	program.WriteString("}\n")
	files["main.go"] = program.String()
	files["vendor/modules.txt"] += vendorModule(tb, files)

	for name, body := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			tb.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			tb.Fatal(err)
		}
	}
}

// vendorModule adds the non-test sources of every library package to files and returns their lines of modules.txt.
func vendorModule(tb testing.TB, files map[string]string) string {
	tb.Helper()
	_, self, _, ok := runtime.Caller(0)
	if !ok {
		tb.Fatal("no caller path")
	}
	root := filepath.Join(filepath.Dir(self), "..", "..")
	paths, err := filepath.Glob(filepath.Join(root, "*", "*.go"))
	if err != nil {
		tb.Fatal(err)
	}
	var packages strings.Builder
	last := ""
	for _, path := range paths {
		pkg, name := filepath.Base(filepath.Dir(path)), filepath.Base(path)
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		body, err := os.ReadFile(path) //nolint:gosec // G304: this module
		if err != nil {
			tb.Fatal(err)
		}
		files["vendor/"+modulePath+"/"+pkg+"/"+name] = string(body)
		if pkg != last {
			packages.WriteString(modulePath + "/" + pkg + "\n")
			last = pkg
		}
	}
	return packages.String()
}
