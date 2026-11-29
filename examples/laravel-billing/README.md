# laravel-billing

A small Laravel 11 billing service used to test the PHP extractor. It is not
meant to run as is.

`sremap-out/` holds what `sremap scan examples/laravel-billing` produces.
`go test ./cmd/sremap -run TestExamples` checks it, and `-update` rewrites it.

Things it does on purpose:

- `TaxClient` calls the tax API with curl and turns off certificate checks.
- `GatewayClient` uses Guzzle with timeouts; the charge job retries five times.
- Database and Redis settings come from `env()` calls in `config/`.
