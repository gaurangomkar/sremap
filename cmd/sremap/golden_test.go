package main

import (
	"context"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/gaurangomkar/sremap/internal/render"
	"github.com/gaurangomkar/sremap/internal/scan"
)

var update = flag.Bool("update", false, "rewrite the example outputs under examples/")

// TestExamples scans each example service under examples/ that has a
// sremap-out directory and compares the result with what is committed.
// Run "go test ./cmd/sremap -run TestExamples -update" after changing an
// extractor, then read the diff.
func TestExamples(t *testing.T) {
	dirs, err := filepath.Glob("../../examples/*/sremap-out")
	if err != nil {
		t.Fatal(err)
	}
	if len(dirs) == 0 {
		t.Fatal("no examples found")
	}
	for _, golden := range dirs {
		root := filepath.Dir(golden)
		t.Run(filepath.Base(root), func(t *testing.T) {
			inv, err := scan.Run(context.Background(), root, scan.Options{Version: "example"})
			if err != nil {
				t.Fatal(err)
			}
			if len(inv.Warnings) > 0 {
				t.Errorf("warnings: %v", inv.Warnings)
			}
			out := golden
			if !*update {
				out = t.TempDir()
			}
			if err := write(out, inv, render.Options{}); err != nil {
				t.Fatal(err)
			}
			if *update {
				return
			}
			for _, name := range []string{"inventory.json", "OPERATIONS.md", "dependencies.mmd"} {
				want, err := os.ReadFile(filepath.Join(golden, name))
				if err != nil {
					t.Fatal(err)
				}
				got, err := os.ReadFile(filepath.Join(out, name))
				if err != nil {
					t.Fatal(err)
				}
				if string(got) != string(want) {
					t.Errorf("%s differs from the committed copy; rerun with -update and check the diff", name)
				}
			}
		})
	}
}
