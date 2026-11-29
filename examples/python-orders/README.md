# python-orders

A small FastAPI orders service used to test the Python extractor. It is not
meant to run as is.

`sremap-out/` holds what `sremap scan examples/python-orders` produces.
`go test ./cmd/sremap -run TestExamples` checks it, and `-update` rewrites it.

Things it does on purpose:

- `orders/clients/fraud.py` calls `requests.post` with no timeout, which
  shows up as a gap.
- Settings come from a pydantic `BaseSettings` class with an `ORDERS_`
  prefix, plus two plain `os.getenv` reads.
