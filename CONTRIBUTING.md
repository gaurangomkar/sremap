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

CI runs `go vet`, `go test -race` and golangci-lint v2. To run the linter locally:

```sh
golangci-lint run ./...
```

## Layout

| Path | What lives there |
|---|---|
| `cmd/sremap` | the CLI |
| `internal/inventory` | the `Fact` and `Gap` types everything else shares |
| `internal/extract` | the `Extractor` interface and registry |
| `internal/extract/golang` | the Go extractor, one file per area (calls, config, metrics, routes) |
| `internal/extract/node` | the regex-based TypeScript/JavaScript extractor |
| `internal/gaps` | repo-wide gap rules that look at all facts together |
| `internal/scan` | walks the tree and runs extractors in parallel |
| `internal/render` | JSON, Markdown and Mermaid output, plus the runbook template |
| `internal/llm` | optional prose polish |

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

1. Create `internal/extract/<lang>/` with a type that implements `Extractor`.
2. Register it in `Default()` in `internal/scan/scan.go`.
3. Use the same `Kind` and `Category` values the Go extractor uses where they fit (`dependency/http`, `config/env`, `metric/prometheus`, `endpoint/http` with a `role` attribute, and so on). The renderers and gap rules key off those, so matching them means the new language shows up in the runbook for free.
4. Set `Location` on every fact. A fact without a line number is not useful to anyone.
5. Mark anything matched on a name rather than a known API as `inventory.Heuristic`.
6. Add fixtures under `internal/extract/<lang>/testdata/` and table tests against them.

If the language has generated files with a standard header, add an `IsGenerated(src []byte) bool` method and the scanner will skip them by default.

You do not need a full parser to start. A regex-based extractor that finds `os.environ["X"]` and `requests.get("...")` is a fine first version as long as its facts are marked heuristic.

## Adding a library to the Go extractor

Most libraries are one line:

- import-level facts (a client library is used here) go in the table in `internal/extract/golang/libs.go`
- call-level facts (this function opens a connection) go in the `calls` table in `calls.go`

Add a case to the matching fixture in `testdata/` and a check in the test.

## Golden files

`internal/render` compares output with files in `internal/render/testdata`. If you change the output on purpose, regenerate them and read the diff:

```sh
go test ./internal/render -update
git diff internal/render/testdata
```

If you change extraction, regenerate the alertmanager example too:

```sh
git clone --depth 1 https://github.com/prometheus/alertmanager /tmp/alertmanager
go run ./cmd/sremap scan /tmp/alertmanager --exclude examples --out examples/alertmanager
```

## Pull requests

- Keep them small and focused. Several small PRs beat one large one.
- Write commit messages that say what changed and why, in plain words.
- Never print or store secrets. If an extractor reads connection strings, record the driver or host, not the string.
