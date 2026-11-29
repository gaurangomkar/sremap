# Contributing

Thanks for taking a look. Bug reports with a small code sample are just as useful as pull requests.

## Setup

You need Go 1.23 or newer.

```sh
git clone https://github.com/gaurangomkar/sremap
cd sremap
go test ./...
go run ./cmd/sremap scan /path/to/some/service
```

## Layout

| Path | What lives there |
|---|---|
| `cmd/sremap` | the CLI, plus the golden test over `examples/` |
| `internal/inventory` | the `Fact` and `Gap` types everything else shares |
| `internal/extract` | the `Extractor` interface and registry |
| `internal/extract/golang` | the Go extractor, built on `go/parser` and `go/ast`, one file per area |
| `internal/extract/syntax` | the shared tree-sitter engine the other languages are built on |
| `internal/extract/{python,javascript,jvm,csharp,ruby,php}` | one package per language on top of `syntax` |
| `internal/extract/exttest` | table-driven test helper for extractors |
| `internal/gaps` | repo-wide gap rules that look at all facts together |
| `internal/scan` | walks the tree, runs extractors in parallel and tidies duplicate facts |
| `internal/render` | JSON, Markdown and Mermaid output, plus the runbook template |
| `internal/llm` | optional prose polish |
| `examples/` | one small service per language with its committed output, and alertmanager as a real-world sample |

## Adding a library

For every language except Go, libraries live in the `libs` table in `internal/extract/<lang>/rules.go`. Most are one line: the import or package name, the kind of fact, the category and the label shown in the report.

```go
L("httpx", dep, "http", "httpx"),
```

Calls that name a target, set a timeout or define a route go in the `rules` table next to it. Look at a neighbouring rule for the same kind of library and copy it. Things a table cannot express (reading a config file, following a builder chain) go in `hooks.go`.

For Go, import-level facts go in `internal/extract/golang/libs.go` and call-level facts in the `calls` table in `calls.go`.

Then add a case to the package's tests (see [Tests](#tests)).

## Adding a language

An extractor gets one file at a time and returns facts:

```go
type Extractor interface {
	Name() string                              // short id, e.g. "python"
	Language() string                          // shown in the report, e.g. "Python"
	Match(path string, includeTests bool) bool // does this extractor want the file?
	Extract(ctx context.Context, f File) (Result, error)
}
```

You can implement that directly, but the easier path is the `syntax` engine, which does the parsing, import tracking, comment and string handling, and fact building for you. A language is then mostly data:

```go
var Language = &syntax.Language{
	ID:      "python",
	Name:    "Python",
	Exts:    []string{".py"},
	Grammar: func(string) *ts.Language { return grammar.Language() },
	IsTest:  isTest,
	Adapter: adapter{}, // how this grammar spells calls, imports, strings and assignments
	Libs:    libs,      // which imports mean which library
	Rules:   rules,     // which calls produce which facts
}
```

`internal/extract/python` is the smallest complete example and a good one to copy. `internal/extract/csharp` shows a richer one, including a second extractor for a config file format. Grammars come from `github.com/odvcencio/gotreesitter/grammars/<lang>`, which is pure Go, so the binary stays static.

Steps:

1. Create `internal/extract/<lang>/` with the language definition, an adapter, and `libs` and `rules` tables.
2. Register it in `Default()` in `internal/scan/scan.go`.
3. Use the same `Kind` and `Category` values the other languages use (`dependency/http`, `config/env`, `metric/prometheus`, `endpoint/http` with a `role` attribute, and so on). The renderers and gap rules key off those, so matching them means the new language shows up in the runbook for free.
4. Set `Location` on every fact. A fact without a line number is not useful to anyone.
5. Mark anything matched on a name rather than a known API as `inventory.Heuristic`.
6. Write tests and add an example (see below).
7. Add the language to the table in the README.

If the language has generated files with a standard header, the engine already skips the common ones. Test files are skipped through `IsTest`.

## Tests

Extractor tests use `internal/extract/exttest`. Each case is a snippet and the facts it must and must not produce:

```go
exttest.Run(t, python.New(), "app.py", []exttest.Case{{
	Name: "requests timeout",
	Src:  "import requests\nrequests.get(\"https://api.example.com\", timeout=3)\n",
	Want: []string{"2 dependency/http https://api.example.com", "2 resilience/timeout 3"},
}, {
	Name: "urls in comments and strings are not calls",
	Src:  "# requests.get(\"https://a.example.com\")\nx = \"requests.get('https://b.example.com')\"\n",
	None: true,
}})
```

Every language has per-detector cases like these, negative cases for comments and strings, and a fixture under `testdata/`. Please add both a positive and a negative case for anything new.

Each language also has an example service under `examples/` whose output is committed. `go test ./cmd/sremap -run TestExamples` scans each one and compares with `sremap-out/`. A new example needs an empty `sremap-out/` directory before the first `-update`.

CI runs `go vet`, the tests with `-race` on Linux, macOS and Windows, one job per language, a cross-build for all six release targets with `CGO_ENABLED=0`, and golangci-lint v2. To run the linter locally:

```sh
golangci-lint run ./...
```

## Golden files

If you change the output on purpose, regenerate the golden files and read the diff:

```sh
go test ./internal/render -update
go test ./cmd/sremap -run TestExamples -update
git diff internal/render/testdata examples
```

The alertmanager sample is not part of the tests. Regenerate it at the same commit when the output changes in a way worth showing:

```sh
git clone https://github.com/prometheus/alertmanager /tmp/alertmanager
git -C /tmp/alertmanager checkout 562507728c2e0b32be4aaa14599b81bf3c107d84
go build -o /tmp/sremap ./cmd/sremap
(cd /tmp/alertmanager && /tmp/sremap scan . --exclude examples --out "$OLDPWD/examples/alertmanager")
```

## Pull requests

- Keep them small and focused. Several small PRs beat one large one.
- Write commit messages that say what changed and why, in plain words.
- Never print or store secrets. If an extractor reads connection strings, record the driver or host, not the string.
