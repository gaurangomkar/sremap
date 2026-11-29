# sremap

[![ci](https://github.com/gaurangomkar/sremap/actions/workflows/ci.yml/badge.svg)](https://github.com/gaurangomkar/sremap/actions/workflows/ci.yml)

sremap reads a service's source code and writes down what an on-call engineer needs to know about it: what it talks to, which timeouts and retries are set, which env vars and flags it reads, what metrics it exports, where its health checks are, and what looks missing.

It works offline and does not need an LLM. Every fact in the output points at the file and line it came from, so you can check it.

You get three files:

- `inventory.json`: every fact with a `file:line` citation, for scripts and diffs
- `OPERATIONS.md`: a draft runbook plus tables for dependencies, timeouts, config, metrics, endpoints and gaps
- `dependencies.mmd`: a Mermaid diagram of the service and its outbound dependencies

Go and Node.js (TypeScript and JavaScript) are supported today. The extractor interface is small so other languages can be added (see [CONTRIBUTING.md](CONTRIBUTING.md)).

## Install

```sh
go install github.com/gaurangomkar/sremap/cmd/sremap@latest
```

Or grab a binary from the releases page once there is one.

## Usage

```sh
sremap scan ./path/to/service
```

This writes to `./sremap-out`. Useful flags:

| Flag | What it does |
|---|---|
| `--out DIR` | where to write the three files (default `sremap-out`) |
| `--exclude GLOB` | skip paths or directory names, e.g. `--exclude examples,internal/mock` |
| `--include-tests` | also scan `_test.go` files |
| `--include-generated` | also scan files marked `Code generated ... DO NOT EDIT` |
| `--link-base URL` | prefix for citation links; by default sremap builds `<origin>/blob/<HEAD>` from `.git` |
| `--fail-on SEVERITY` | exit 3 if there is a gap at that severity or worse, for CI |
| `--llm none\|openai\|anthropic\|ollama` | optionally rewrite the runbook prose (see below) |

`vendor`, `testdata`, `node_modules` and hidden directories are always skipped.

## Example: prometheus/alertmanager

The full output is in [examples/alertmanager](examples/alertmanager). It was made with:

```
$ sremap scan . --exclude examples --out sremap-out
sremap: scanned 185 files in alertmanager
  17 dependencies, 29 endpoints, 99 metrics, 115 config entries, 20 timeouts/retries
  1 gap (high 0, medium 0, low 1, info 0)
wrote sremap-out/OPERATIONS.md
```

A few lines from the generated runbook:

> **Is it up?**
>
> Hit the liveness route. A failure here means the process is up but unhealthy, or not up at all.
>
> - `curl -fsS http://<host>:<port>/-/healthy` ([httpserver/httpserver.go:51](https://github.com/prometheus/alertmanager/blob/562507728c2e0b32be4aaa14599b81bf3c107d84/httpserver/httpserver.go#L51), [httpserver/httpserver.go:55](https://github.com/prometheus/alertmanager/blob/562507728c2e0b32be4aaa14599b81bf3c107d84/httpserver/httpserver.go#L55))
>
> **Dependencies**
>
> - **Kafka (franz-go)** (kafka) used in `eventrecorder`, `kafka`. Timeouts: `kafka.DefaultPingTimeout` ([eventrecorder/kafka.go:233](https://github.com/prometheus/alertmanager/blob/562507728c2e0b32be4aaa14599b81bf3c107d84/eventrecorder/kafka.go#L233)), `ko.flushBudget` ([eventrecorder/kafka.go:373](https://github.com/prometheus/alertmanager/blob/562507728c2e0b32be4aaa14599b81bf3c107d84/eventrecorder/kafka.go#L373)), `DefaultPingTimeout` ([kafka/client.go:115](https://github.com/prometheus/alertmanager/blob/562507728c2e0b32be4aaa14599b81bf3c107d84/kafka/client.go#L115)).
> - **SMTP (target from runtime config)** (smtp) used in `notify/email`. No timeout found in the same package.
> - **AWS SDK v2: sns** (aws) used in `notify/sns`. No timeout found in the same package.

The gap it found:

| Severity | Rule | Finding | Where |
|---|---|---|---|
| low | `pprof-on-default-mux` | net/http/pprof is imported, which adds /debug/pprof/ to http.DefaultServeMux. Make sure that mux is not exposed publicly. | [httpserver/httpserver.go:19](https://github.com/prometheus/alertmanager/blob/562507728c2e0b32be4aaa14599b81bf3c107d84/httpserver/httpserver.go#L19) |

Some of the 88 flags it picked up from kingpin, with defaults:

| Flag | Default | Help | Where |
|---|---|---|---|
| `--storage.path` | `data/` | Base path for data storage. | [cmd/alertmanager/main.go:54](https://github.com/prometheus/alertmanager/blob/562507728c2e0b32be4aaa14599b81bf3c107d84/cmd/alertmanager/main.go#L54) |
| `--data.retention` | `120h` | How long to keep data for. | [cmd/alertmanager/main.go:55](https://github.com/prometheus/alertmanager/blob/562507728c2e0b32be4aaa14599b81bf3c107d84/cmd/alertmanager/main.go#L55) |
| `--alerts.gc-interval` | `30m` | Interval between alert GC. | [cmd/alertmanager/main.go:60](https://github.com/prometheus/alertmanager/blob/562507728c2e0b32be4aaa14599b81bf3c107d84/cmd/alertmanager/main.go#L60) |

And one fact from `inventory.json`:

```json
{
  "kind": "endpoint",
  "category": "http",
  "name": "/-/ready",
  "detail": "GET /-/ready",
  "attrs": { "method": "GET", "register": "Get", "role": "readiness" },
  "location": { "file": "httpserver/httpserver.go", "line": 58 },
  "package": "httpserver",
  "confidence": "heuristic",
  "extractor": "go"
}
```

The diagram:

```mermaid
graph LR
  svc["alertmanager"]
  clients(("clients")) -->|"api, debug, liveness, metrics, readiness, reload"| svc
  p0["cli"]
  svc --> p0
  p0 --> d0
  p1["eventrecorder"]
  svc --> p1
  p1 --> d1
  p1 --> d0
  p2["kafka"]
  svc --> p2
  p2 --> d1
  p3["notify"]
  svc --> p3
  p3 --> d0
  p3 --> d2
  p4["notify/email"]
  svc --> p4
  p4 --> d3
  p5["notify/jira"]
  svc --> p5
  p5 --> d2
  p6["notify/opsgenie"]
  svc --> p6
  p6 --> d2
  p7["notify/sns"]
  svc --> p7
  p7 --> d4
  p7 --> d5
  d0[("HTTP client from config<br/>http")]
  d1[("Kafka (franz-go)<br/>kafka")]
  d2[("HTTP (target from runtime config)<br/>http")]
  d3[("SMTP (target from runtime config)<br/>smtp")]
  d4[("AWS SDK v2: sns<br/>aws")]
  d5[("AWS SDK v2: sts<br/>aws")]
```

## What the Go extractor finds

| Area | Examples |
|---|---|
| Outbound calls | `net/http` requests and clients, gRPC dials, `database/sql` and pgx, go-redis, mongo, gocql, Kafka (kafka-go, sarama, confluent, franz-go), NATS, AMQP, Pub/Sub, AWS SDK v2, SMTP |
| Timeouts and retries | `http.Client`, `http.Transport`, `http.Server` and `net.Dialer` timeouts, `context.WithTimeout`, redis and kafka options, cenkalti/backoff, retry-go, go-retry, retryablehttp, gobreaker, hystrix, go-resiliency, `rate.NewLimiter` |
| Config | `os.Getenv` and `LookupEnv`, `flag` and `pflag`, kingpin flags with defaults and `Envar`, viper keys, `env` and `envconfig` struct tags, OpenFeature, LaunchDarkly, Unleash and Flagsmith flag names |
| Metrics | Prometheus collectors (including `promauto` and `NewDesc`), OpenTelemetry instruments, `expvar` |
| Endpoints | `http.Handle`, ServeMux patterns like `GET /x`, chi, gorilla/mux, gin, echo and `prometheus/common/route` style routers, gRPC service registration and the gRPC health service, pprof |
| Telemetry | logging libraries (slog, zap, zerolog, logrus, go-kit, klog, promslog and others), OpenTelemetry tracing |

Facts found through a known API are marked `declared`. Facts matched on method names (most router calls, for example) are marked `heuristic`.

Connection strings are never copied into the output. For `sql.Open` sremap records the driver name only, and any user and password in a URL literal is replaced with `REDACTED`.

### Gap rules

Per file: `default-http-client`, `http-client-no-timeout`, `http-server-no-read-timeout`, `listen-without-timeouts`, `plaintext-grpc`, `sql-pool-defaults`, `pprof-on-default-mux`.

Across the repo: `no-health-endpoint`, `no-readiness-endpoint`, `no-metrics`, `no-timeouts`, `no-retry-or-breaker`, `no-tracing`, `no-logging-library`.

## Node.js support

The `.ts` and `.js` extractor is a regex first pass that marks every fact `heuristic`. It finds env vars, HTTP calls and timeouts, common database/queue imports, `prom-client` counters, Express/Fastify/NestJS routes and logging libraries. It skips `node_modules`, `dist`, `*.d.ts` and test files by default, and redacts credentials in URL literals.

## LLM polish (optional)

With `--llm` set, sremap sends each runbook section it already wrote to a model and asks for clearer wording. The model never sees your code. If the rewrite adds or drops a citation, or adds a code span that was not in the input, sremap keeps its own text and prints a warning.

| Provider | Needs | Default model |
|---|---|---|
| `openai` | `OPENAI_API_KEY`, optional `OPENAI_BASE_URL` for compatible servers | `gpt-4.1-mini` |
| `anthropic` | `ANTHROPIC_API_KEY` | `claude-sonnet-4-5` |
| `ollama` | a running Ollama, `OLLAMA_HOST` if not on localhost | `llama3.1` |

Pass `--model` to pick something else.

## Limits

This is static analysis without type checking, so it has blind spots:

- Calls through your own wrappers are not followed. Alertmanager's integrations (Slack, PagerDuty and so on) all go through one helper, so they show up as a single "HTTP (target from runtime config)" entry.
- Targets that come from config files are shown as runtime targets, not hostnames.
- Route detection is name-based and can pick up false positives on custom types with a `Get` or `Handle` method.
- Node.js matching does not resolve TypeScript types or imports.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). Issues labelled [good first issue](https://github.com/gaurangomkar/sremap/labels/good%20first%20issue) are a good place to start.

## License

Apache-2.0, see [LICENSE](LICENSE).
