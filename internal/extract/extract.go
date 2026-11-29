// Package extract defines how language support plugs into sremap.
//
// An Extractor reads one source file at a time and returns facts and any
// file-level gaps it can see. Repo-wide gaps (for example "no health endpoint
// anywhere") are worked out later from the combined facts, so an extractor
// only has to care about the file in front of it.
//
// To add a language, implement Extractor and add it to scan.Default in
// internal/scan/scan.go. See CONTRIBUTING.md for a walkthrough.
package extract

import (
	"context"

	"github.com/gaurangomkar/sremap/internal/inventory"
)

// File is a source file handed to an extractor.
type File struct {
	Path    string // path relative to the scan root, with forward slashes
	AbsPath string
	Package string // directory relative to the root, "." for the root
	Src     []byte
}

// Result is what an extractor found in one file.
type Result struct {
	Facts []inventory.Fact
	Gaps  []inventory.Gap
}

// Extractor finds operational facts in source files of one language.
type Extractor interface {
	// Name is a short id such as "go". It is written into every fact.
	Name() string
	// Language is the name used in the report, such as "Go".
	Language() string
	// Match reports whether the extractor wants this file. path is relative
	// to the root. Test files should be skipped unless includeTests is set.
	Match(path string, includeTests bool) bool
	// Extract parses one file. A parse error should be returned as an error;
	// the scanner records it as a warning and carries on.
	Extract(ctx context.Context, f File) (Result, error)
}

// Patterned is implemented by extractors that can list the files they
// read, for `sremap languages`.
type Patterned interface {
	Patterns() []string
}
