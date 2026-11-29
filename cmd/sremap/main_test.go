package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gaurangomkar/sremap/internal/inventory"
)

const fixture = "../../internal/scan/testdata/svc"

func TestScanWritesFiles(t *testing.T) {
	out := t.TempDir()
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), []string{"scan", fixture, "--out", out}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	for _, f := range []string{"inventory.json", "OPERATIONS.md", "dependencies.mmd"} {
		if _, err := os.Stat(filepath.Join(out, f)); err != nil {
			t.Error(err)
		}
	}
	b, _ := os.ReadFile(filepath.Join(out, "inventory.json"))
	var inv inventory.Inventory
	if err := json.Unmarshal(b, &inv); err != nil {
		t.Fatal(err)
	}
	if inv.Service != "svc" || len(inv.Facts) == 0 {
		t.Errorf("service %q, %d facts", inv.Service, len(inv.Facts))
	}
	md, _ := os.ReadFile(filepath.Join(out, "OPERATIONS.md"))
	if !strings.Contains(string(md), "# Operations: svc") || !strings.Contains(string(md), "```mermaid") {
		t.Error("OPERATIONS.md missing title or diagram")
	}
	if strings.Contains(string(md)+string(b), "s3cret") {
		t.Error("DSN password leaked")
	}
	if !strings.Contains(stdout.String(), "wrote "+filepath.Join(out, "OPERATIONS.md")) {
		t.Errorf("stdout = %q", stdout.String())
	}
}

func TestFailOn(t *testing.T) {
	out := t.TempDir()
	var sink bytes.Buffer
	if code := run(context.Background(), []string{"scan", "-q", "--fail-on", "low", "--out", out, fixture}, &sink, &sink); code != 3 {
		t.Errorf("--fail-on low: exit %d, want 3", code)
	}
	if code := run(context.Background(), []string{"scan", "-q", "--fail-on", "high", "--out", out, fixture}, &sink, &sink); code != 0 {
		t.Errorf("--fail-on high: exit %d, want 0", code)
	}
	if code := run(context.Background(), []string{"scan", "--fail-on", "nope", fixture}, &sink, &sink); code != 2 {
		t.Errorf("bad --fail-on: exit %d, want 2", code)
	}
}

func TestBadArgs(t *testing.T) {
	var sink bytes.Buffer
	cases := [][]string{
		{},
		{"frobnicate"},
		{"scan", "a", "b"},
		{"scan", "--llm", "gpt", "."},
		{"scan", "--no-such-flag"},
	}
	for _, args := range cases {
		if code := run(context.Background(), args, &sink, &sink); code != 2 {
			t.Errorf("%v: exit %d, want 2", args, code)
		}
	}
	if code := run(context.Background(), []string{"scan", "-q", "--out", t.TempDir(), "does-not-exist"}, &sink, &sink); code != 1 {
		t.Errorf("missing path: exit %d, want 1", code)
	}
}

func TestVersion(t *testing.T) {
	var out bytes.Buffer
	if code := run(context.Background(), []string{"version"}, &out, &out); code != 0 || !strings.HasPrefix(out.String(), "sremap ") {
		t.Errorf("exit %d, out %q", code, out.String())
	}
}

func TestLanguages(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run(context.Background(), []string{"languages"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	for _, want := range []string{"Go", "*.py", "*.tsx", "Kotlin", "appsettings*.json", "Gemfile", "*.php", "issues/13"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("languages output missing %q:\n%s", want, stdout.String())
		}
	}
}

func TestShortOutAndWorkers(t *testing.T) {
	out := t.TempDir()
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), []string{"scan", "-o", out, "-workers", "2", fixture}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(out, "OPERATIONS.md")); err != nil {
		t.Error(err)
	}
	if !strings.Contains(stdout.String(), "(Go ") {
		t.Errorf("summary should break files down by language: %q", stdout.String())
	}
}

func TestNothingToScan(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), []string{"scan", "-q", "-o", t.TempDir(), t.TempDir()}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(stderr.String(), "no supported source files") {
		t.Errorf("stderr = %q", stderr.String())
	}
}
