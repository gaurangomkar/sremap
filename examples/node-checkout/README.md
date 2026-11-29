# node-checkout

A small Express checkout service in TypeScript, with a JavaScript worker,
used to test the TypeScript and JavaScript extractors. It is not meant to
run as is.

`sremap-out/` holds what `sremap scan examples/node-checkout` produces.
`go test ./cmd/sremap -run TestExamples` checks it, and `-update` rewrites it.

Things it does on purpose:

- `src/clients/tax.ts` calls the tax vendor with `axios.post` and no timeout.
- The checkout router is mounted under `/api`, which sremap does not follow,
  so its routes show without the prefix. That is a known gap.
