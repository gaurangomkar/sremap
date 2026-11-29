# go-catalog

A small Go catalog service used to test the Go extractor end to end. It is
not a real module and is not meant to build.

`sremap-out/` holds what `sremap scan examples/go-catalog` produces.
`go test ./cmd/sremap -run TestExamples` checks it, and `-update` rewrites it.

Things it does on purpose:

- `pricing.Client` uses an `http.Client` with no timeout.
- The HTTP server sets `ReadHeaderTimeout`; Redis has dial and read timeouts.
