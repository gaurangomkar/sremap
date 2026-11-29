// Command sremap scans a service's source and writes an operational map:
// inventory.json, a draft OPERATIONS.md and a Mermaid dependency diagram.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/gaurangomkar/sremap/internal/extract"
	"github.com/gaurangomkar/sremap/internal/inventory"
	"github.com/gaurangomkar/sremap/internal/llm"
	"github.com/gaurangomkar/sremap/internal/render"
	"github.com/gaurangomkar/sremap/internal/scan"
)

// Set by goreleaser.
var (
	version = "dev"
	commit  = ""
	date    = ""
)

const usage = `sremap builds an operational map of a service from its source code.

Usage:
  sremap scan [flags] [path]   scan path (default ".") and write the report
  sremap languages             list the languages and files sremap reads
  sremap version               print the version

Scan flags:
`

func main() {
	if os.Getenv("GOMEMLIMIT") == "" {
		// A soft limit keeps peak memory on large repos near half of what
		// the default GC settings reach, for about 5% more time.
		debug.SetMemoryLimit(256 << 20)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		newScanFlags(stderr).fs.PrintDefaults()
		return 2
	}
	switch args[0] {
	case "version", "--version", "-version":
		fmt.Fprintln(stdout, versionString())
		return 0
	case "scan":
		return runScan(ctx, args[1:], stdout, stderr)
	case "languages":
		languages(stdout)
		return 0
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		newScanFlags(stdout).fs.PrintDefaults()
		return 0
	}
	fmt.Fprintf(stderr, "sremap: unknown command %q\n\n%s", args[0], usage)
	return 2
}

type scanFlags struct {
	fs               *flag.FlagSet
	out              string
	llm              string
	model            string
	includeTests     bool
	includeGenerated bool
	exclude          multi
	linkBase         string
	failOn           string
	quiet            bool
	workers          int
}

type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(v string) error { *m = append(*m, strings.Split(v, ",")...); return nil }

func newScanFlags(w io.Writer) *scanFlags {
	s := &scanFlags{fs: flag.NewFlagSet("scan", flag.ContinueOnError)}
	s.fs.SetOutput(w)
	s.fs.StringVar(&s.out, "out", "sremap-out", "directory to write inventory.json, OPERATIONS.md and dependencies.mmd")
	s.fs.StringVar(&s.out, "o", "sremap-out", "short for -out")
	s.fs.StringVar(&s.llm, "llm", "none", "polish runbook prose with an LLM: none, openai, anthropic or ollama")
	s.fs.StringVar(&s.model, "model", "", "model name for --llm (each provider has a default)")
	s.fs.BoolVar(&s.includeTests, "include-tests", false, "also scan test files (_test.go, test_*.py, *.spec.ts, src/test/, spec/ and so on)")
	s.fs.BoolVar(&s.includeGenerated, "include-generated", false, "also scan generated files")
	s.fs.Var(&s.exclude, "exclude", "glob of paths or directory names to skip, repeatable or comma separated")
	s.fs.StringVar(&s.linkBase, "link-base", "", "URL prefix for citations (default: <origin>/blob/<HEAD> when the repo has a GitHub-style remote)")
	s.fs.StringVar(&s.failOn, "fail-on", "", "exit with status 3 if there is a gap of this severity or worse: high, medium, low or info")
	s.fs.BoolVar(&s.quiet, "q", false, "do not print the summary")
	s.fs.IntVar(&s.workers, "workers", 0, "files to parse in parallel (default: number of CPUs)")
	return s
}

// parse allows flags before and after the path.
func (s *scanFlags) parse(args []string) (string, error) {
	var pos []string
	for {
		if err := s.fs.Parse(args); err != nil {
			return "", err
		}
		args = s.fs.Args()
		if len(args) == 0 {
			break
		}
		pos = append(pos, args[0])
		args = args[1:]
	}
	switch len(pos) {
	case 0:
		return ".", nil
	case 1:
		return pos[0], nil
	}
	return "", fmt.Errorf("expected one path, got %d: %s", len(pos), strings.Join(pos, " "))
}

var pseudo = regexp.MustCompile(`\d{14}-[0-9a-f]{12}`)

var severityRank = map[string]int{"high": 0, "medium": 1, "low": 2, "info": 3}

func runScan(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	s := newScanFlags(stderr)
	root, err := s.parse(args)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		fmt.Fprintf(stderr, "sremap: %v\n", err)
		return 2
	}
	if _, ok := severityRank[s.failOn]; s.failOn != "" && !ok {
		fmt.Fprintf(stderr, "sremap: --fail-on must be high, medium, low or info\n")
		return 2
	}
	provider, err := llm.New(llm.Config{Provider: s.llm, Model: s.model})
	if err != nil {
		fmt.Fprintf(stderr, "sremap: %v\n", err)
		return 2
	}

	inv, err := scan.Run(ctx, root, scan.Options{
		IncludeTests:     s.includeTests,
		IncludeGenerated: s.includeGenerated,
		Exclude:          s.exclude,
		Version:          shortVersion(),
		Workers:          s.workers,
	})
	if err != nil {
		fmt.Fprintf(stderr, "sremap: %v\n", err)
		return 1
	}

	opt := render.Options{LinkBase: s.linkBase}
	if provider != nil {
		sections, warns := llm.Polish(ctx, provider, render.Runbook(inv, opt))
		opt.Runbook = sections
		inv.Warnings = append(inv.Warnings, warns...)
		for _, w := range warns {
			fmt.Fprintln(stderr, "warning:", w)
		}
	}

	if len(inv.Languages) == 0 {
		fmt.Fprintf(stderr, "sremap: no supported source files found in %s (run `sremap languages` to see what is read)\n", root)
	}
	if err := write(s.out, inv, opt); err != nil {
		fmt.Fprintf(stderr, "sremap: %v\n", err)
		return 1
	}
	if !s.quiet {
		summary(stdout, inv, s.out)
	}
	if s.failOn != "" {
		for _, g := range inv.Gaps {
			if severityRank[string(g.Severity)] <= severityRank[s.failOn] {
				return 3
			}
		}
	}
	return 0
}

func write(dir string, inv *inventory.Inventory, opt render.Options) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	files := []struct {
		name string
		fn   func(io.Writer) error
	}{
		{"inventory.json", func(w io.Writer) error { return render.JSON(w, inv) }},
		{"OPERATIONS.md", func(w io.Writer) error { return render.Markdown(w, inv, opt) }},
		{"dependencies.mmd", func(w io.Writer) error { return render.Mermaid(w, inv) }},
	}
	for _, f := range files {
		var b strings.Builder
		if err := f.fn(&b); err != nil {
			return fmt.Errorf("%s: %w", f.name, err)
		}
		if err := os.WriteFile(filepath.Join(dir, f.name), []byte(b.String()), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func summary(w io.Writer, inv *inventory.Inventory, dir string) {
	files := 0
	for _, n := range inv.Languages {
		files += n
	}
	var langs []string
	for _, l := range sortedByCount(inv.Languages) {
		langs = append(langs, fmt.Sprintf("%s %d", l, inv.Languages[l]))
	}
	fmt.Fprintf(w, "sremap: scanned %d files in %s", files, inv.Root)
	if len(langs) > 0 {
		fmt.Fprintf(w, " (%s)", strings.Join(langs, ", "))
	}
	fmt.Fprintln(w)
	fmt.Fprintf(w, "  %d dependencies, %d endpoints, %d metrics, %d config entries, %d timeouts/retries\n",
		inv.Count(inventory.KindDependency), inv.Count(inventory.KindEndpoint), inv.Count(inventory.KindMetric),
		inv.Count(inventory.KindConfig), inv.Count(inventory.KindResilience))
	sev := map[inventory.Severity]int{}
	for _, g := range inv.Gaps {
		sev[g.Severity]++
	}
	fmt.Fprintf(w, "  %s (high %d, medium %d, low %d, info %d)\n", plural(len(inv.Gaps), "gap"), sev[inventory.High], sev[inventory.Medium], sev[inventory.Low], sev[inventory.Info])
	fmt.Fprintf(w, "wrote %s\n", filepath.Join(dir, "OPERATIONS.md"))
}

// shortVersion is the version written into reports.
func shortVersion() string {
	if version != "dev" {
		return version
	}
	// go install ...@v0.1.0 records the module version. Local builds get a
	// pseudo-version, which is noise in a report, so ignore those.
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" && !pseudo.MatchString(bi.Main.Version) {
		return bi.Main.Version
	}
	return version
}

func versionString() string {
	s := "sremap " + shortVersion()
	if commit != "" {
		s += " (" + commit
		if date != "" {
			s += ", " + date
		}
		s += ")"
	}
	return s
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// sortedByCount returns the keys by count, largest first, then by name.
func sortedByCount(m map[string]int) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if m[keys[i]] != m[keys[j]] {
			return m[keys[i]] > m[keys[j]]
		}
		return keys[i] < keys[j]
	})
	return keys
}

// languages prints what each extractor reads.
func languages(w io.Writer) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "LANGUAGE\tFILES")
	seen := map[string]int{}
	var order []string
	pats := map[string][]string{}
	for _, e := range scan.Default().All() {
		l := e.Language()
		if _, ok := seen[l]; !ok {
			seen[l] = len(order)
			order = append(order, l)
		}
		if p, ok := e.(extract.Patterned); ok {
			pats[l] = append(pats[l], p.Patterns()...)
		}
	}
	for _, l := range order {
		fmt.Fprintf(tw, "%s\t%s\n", l, strings.Join(pats[l], " "))
	}
	_ = tw.Flush()
	fmt.Fprintln(w, "\nRust is planned: https://github.com/gaurangomkar/sremap/issues/13")
}
