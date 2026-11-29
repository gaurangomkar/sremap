# rails-inventory

A small Rails inventory service with a Sidekiq worker, used to test the Ruby
extractor. It is not meant to boot as is.

`sremap-out/` holds what `sremap scan examples/rails-inventory` produces.
`go test ./cmd/sremap -run TestExamples` checks it, and `-update` rewrites it.

Things it does on purpose:

- `SupplierClient` builds a Faraday connection with no timeout and no retry.
- `WarehouseClient` has both, and `RestockJob` retries through Sidekiq.
- The supplier feed is fetched with TLS verification turned off.
