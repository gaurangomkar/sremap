# jvm-payments

A small Spring Boot payments service, mostly Java with one Kotlin listener,
used to test the Java, Kotlin and Spring config extractors. It is not meant
to build as is.

`sremap-out/` holds what `sremap scan examples/jvm-payments` produces.
`go test ./cmd/sremap -run TestExamples` checks it, and `-update` rewrites it.

Things it does on purpose:

- `FxRates.java` builds a `RestTemplate` by hand with no timeouts.
- Most of the wiring lives in `application.yml`: the datasource, Kafka,
  Redis, actuator probes and resilience4j instances.
