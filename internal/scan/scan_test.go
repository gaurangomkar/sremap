package scan

import (
	"context"
	"strings"
	"testing"

	"github.com/gaurangomkar/sremap/internal/inventory"
)

func envNames(inv *inventory.Inventory) map[string]bool {
	out := map[string]bool{}
	for _, f := range inv.ByKind(inventory.KindConfig) {
		if f.Category == "env" {
			out[f.Name] = true
		}
	}
	return out
}

func TestRun(t *testing.T) {
	inv, err := Run(context.Background(), "testdata/svc", Options{Version: "test"})
	if err != nil {
		t.Fatal(err)
	}
	if inv.Service != "svc" {
		t.Errorf("service = %q, want svc (go.mod major version dropped)", inv.Service)
	}
	if inv.Languages["Go"] != 2 {
		t.Errorf("Go files = %d, want 2", inv.Languages["Go"])
	}
	env := envNames(inv)
	if !env["SVC_ADDR"] {
		t.Error("SVC_ADDR not found")
	}
	for _, skip := range []string{"ONLY_IN_TESTS", "ONLY_IN_GENERATED", "ONLY_IN_HIDDEN", "ONLY_IN_VENDOR"} {
		if env[skip] {
			t.Errorf("%s should be skipped by default", skip)
		}
	}
	var warnedBroken, warnedGen bool
	for _, w := range inv.Warnings {
		warnedBroken = warnedBroken || strings.HasPrefix(w, "internal/store/broken.go")
		warnedGen = warnedGen || strings.Contains(w, "skipped 1 generated")
	}
	if !warnedBroken || !warnedGen {
		t.Errorf("warnings = %q", inv.Warnings)
	}
	for _, f := range inv.Facts {
		if strings.Contains(f.Name+f.Detail, "s3cret") {
			t.Fatalf("DSN leaked into %+v", f)
		}
		if f.Package == "" || f.Location.File == "" || f.Location.Line == 0 {
			t.Errorf("fact without location: %+v", f)
		}
	}
	rules := map[string]bool{}
	for _, g := range inv.Gaps {
		rules[g.Rule] = true
	}
	if !rules["no-metrics"] || !rules["no-timeouts"] || rules["no-health-endpoint"] {
		t.Errorf("gaps = %v", rules)
	}
}

func TestRunNode(t *testing.T) {
	inv, err := Run(context.Background(), "testdata/node", Options{Version: "test"})
	if err != nil {
		t.Fatal(err)
	}
	if inv.Languages["Node.js"] != 2 {
		t.Errorf("Node.js files = %d, want 2", inv.Languages["Node.js"])
	}
	env := envNames(inv)
	for _, want := range []string{"APP_PORT", "QUEUE_URL"} {
		if !env[want] {
			t.Errorf("%s not found", want)
		}
	}
	for _, skip := range []string{"ONLY_IN_DTS", "ONLY_IN_DIST", "ONLY_IN_TEST", "ONLY_IN_NODE_MODULES"} {
		if env[skip] {
			t.Errorf("%s should be skipped by default", skip)
		}
	}
	for _, f := range inv.Facts {
		if f.Extractor == "node" && f.Confidence != inventory.Heuristic {
			t.Errorf("node fact %q is not heuristic: %+v", f.Name, f)
		}
	}
}

func TestRunOptions(t *testing.T) {
	inv, err := Run(context.Background(), "testdata/svc", Options{IncludeTests: true, IncludeGenerated: true, Exclude: []string{"cmd"}, Workers: 1})
	if err != nil {
		t.Fatal(err)
	}
	env := envNames(inv)
	if !env["ONLY_IN_TESTS"] || !env["ONLY_IN_GENERATED"] {
		t.Errorf("include flags ignored: %v", env)
	}
	if env["SVC_ADDR"] {
		t.Error("--exclude cmd ignored")
	}
}

func TestRunNotDir(t *testing.T) {
	if _, err := Run(context.Background(), "scan.go", Options{}); err == nil {
		t.Error("expected error for a file")
	}
}

func TestWebURL(t *testing.T) {
	for in, want := range map[string]string{
		"git@github.com:prometheus/alertmanager.git":      "https://github.com/prometheus/alertmanager",
		"https://github.com/prometheus/alertmanager.git":  "https://github.com/prometheus/alertmanager",
		"https://user:token@github.com/acme/private.git":  "https://github.com/acme/private",
		"ssh://git@gitlab.example.com:2222/team/repo.git": "https://gitlab.example.com/team/repo",
		"/some/local/path": "",
	} {
		if got := WebURL(in); got != want {
			t.Errorf("WebURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestOriginURL(t *testing.T) {
	cfg := "[core]\n\tbare = false\n[remote \"upstream\"]\n\turl = https://github.com/a/b\n[remote \"origin\"]\n\turl = git@github.com:c/d.git\n"
	if got := originURL(cfg); got != "https://github.com/c/d" {
		t.Errorf("originURL = %q", got)
	}
}
