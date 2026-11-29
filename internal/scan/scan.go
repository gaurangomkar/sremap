// Package scan walks a directory, runs the matching extractor on each file
// and builds an inventory.
package scan

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/gaurangomkar/sremap/internal/extract"
	"github.com/gaurangomkar/sremap/internal/extract/csharp"
	"github.com/gaurangomkar/sremap/internal/extract/golang"
	"github.com/gaurangomkar/sremap/internal/extract/javascript"
	"github.com/gaurangomkar/sremap/internal/extract/jvm"
	"github.com/gaurangomkar/sremap/internal/extract/php"
	"github.com/gaurangomkar/sremap/internal/extract/python"
	"github.com/gaurangomkar/sremap/internal/extract/ruby"
	"github.com/gaurangomkar/sremap/internal/gaps"
	"github.com/gaurangomkar/sremap/internal/inventory"
)

// Options control a scan.
type Options struct {
	IncludeTests     bool
	IncludeGenerated bool
	// Exclude holds glob patterns matched against the relative path and
	// against each directory name, e.g. "examples" or "internal/mock/*".
	Exclude []string
	// Registry defaults to Default().
	Registry *extract.Registry
	// Version is written into the inventory.
	Version string
	// Workers defaults to the number of CPUs.
	Workers int
}

// Default returns the registry with every built-in extractor. New languages
// get added here.
func Default() *extract.Registry {
	return extract.NewRegistry(
		golang.New(),
		python.New(),
		javascript.NewTypeScript(),
		javascript.NewJavaScript(),
		jvm.NewJava(),
		jvm.NewConfig(), // before Kotlin, so build.gradle.kts lands here
		jvm.NewKotlin(),
		csharp.New(),
		csharp.NewConfig(),
		ruby.New(),
		php.New(),
	)
}

// skipDirs are never descended into.
var skipDirs = map[string]bool{
	".git": true, "vendor": true, "node_modules": true, "testdata": true,
	"third_party": true, "_output": true,
	// build output and package caches for the other languages
	"dist": true, "target": true, "obj": true, "bin": true, "__pycache__": true,
	"venv": true, "site-packages": true, "bower_components": true,
}

// generated is implemented by extractors that can tell a generated file
// apart from a hand-written one.
type generated interface {
	IsGenerated(src []byte) bool
}

type job struct {
	ex   extract.Extractor
	file extract.File
}

// Run scans root and returns the inventory, with gaps applied and sorted.
func Run(ctx context.Context, root string, opt Options) (*inventory.Inventory, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	st, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	if !st.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", root)
	}
	reg := opt.Registry
	if reg == nil {
		reg = Default()
	}
	workers := opt.Workers
	if workers <= 0 {
		workers = runtime.NumCPU()
	}

	inv := &inventory.Inventory{
		Tool:      "sremap",
		Version:   opt.Version,
		Service:   serviceName(abs),
		Root:      filepath.Base(abs),
		Languages: map[string]int{},
		Facts:     []inventory.Fact{},
		Gaps:      []inventory.Gap{},
	}
	inv.RepoURL, inv.Commit = gitInfo(abs)

	jobs := make(chan job)
	var (
		mu       sync.Mutex
		wg       sync.WaitGroup
		skipped  int
		tooBig   int
		warnings []string
	)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				// files are read here rather than in the walk, so reads
				// overlap with parsing on large repos
				src, err := os.ReadFile(j.file.AbsPath)
				if err != nil {
					mu.Lock()
					warnings = append(warnings, err.Error())
					mu.Unlock()
					continue
				}
				if g, ok := j.ex.(generated); ok && !opt.IncludeGenerated && g.IsGenerated(src) {
					mu.Lock()
					skipped++
					mu.Unlock()
					continue
				}
				j.file.Src = src
				res, err := j.ex.Extract(ctx, j.file)
				mu.Lock()
				if err != nil {
					warnings = append(warnings, fmt.Sprintf("%s: %v", j.file.Path, err))
				} else {
					inv.Facts = append(inv.Facts, res.Facts...)
					inv.Gaps = append(inv.Gaps, res.Gaps...)
					inv.Languages[j.ex.Language()]++
				}
				mu.Unlock()
			}
		}()
	}

	walkErr := filepath.WalkDir(abs, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			mu.Lock()
			warnings = append(warnings, err.Error())
			mu.Unlock()
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		rel, _ := filepath.Rel(abs, p)
		rel = filepath.ToSlash(rel)
		name := d.Name()
		if d.IsDir() {
			if rel != "." && (skipDirs[name] || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") || excluded(rel, name, opt.Exclude)) {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || excluded(rel, name, opt.Exclude) {
			return nil
		}
		ex := reg.For(rel, opt.IncludeTests)
		if ex == nil {
			return nil
		}
		if info, err := d.Info(); err == nil && info.Size() > MaxFileSize {
			// bundles, vendored blobs and generated data; never worth reading
			mu.Lock()
			tooBig++
			mu.Unlock()
			return nil
		}
		pkg := path.Dir(rel)
		jobs <- job{ex, extract.File{Path: rel, AbsPath: p, Package: pkg}}
		return nil
	})
	close(jobs)
	wg.Wait()
	if walkErr != nil {
		return nil, walkErr
	}
	if skipped > 0 {
		warnings = append(warnings, fmt.Sprintf("skipped %d generated files (use --include-generated to scan them)", skipped))
	}
	if tooBig > 0 {
		warnings = append(warnings, fmt.Sprintf("skipped %d files larger than %d MB", tooBig, MaxFileSize>>20))
	}
	inv.Warnings = warnings

	tidy(inv)
	gaps.Apply(inv)
	inv.Sort()
	sortStrings(inv.Warnings)
	return inv, nil
}

// MaxFileSize is the largest file a scan reads. Source files past this are
// almost always bundles or generated code.
const MaxFileSize = 2 << 20

func excluded(rel, name string, patterns []string) bool {
	for _, pat := range patterns {
		pat = strings.TrimSuffix(filepath.ToSlash(pat), "/")
		if ok, _ := path.Match(pat, rel); ok {
			return true
		}
		if ok, _ := path.Match(pat, name); ok {
			return true
		}
		if strings.HasPrefix(rel, pat+"/") {
			return true
		}
	}
	return false
}
