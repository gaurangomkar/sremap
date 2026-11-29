# sremap

[![ci](https://github.com/gaurangomkar/sremap/actions/workflows/ci.yml/badge.svg)](https://github.com/gaurangomkar/sremap/actions/workflows/ci.yml)

sremap reads a service's source code and writes down what an on-call engineer needs to know about it: what it talks to, which timeouts and retries are set, which env vars and flags it reads, what metrics it exports, where its health checks are, and what looks missing.

It runs offline as a single binary and does not need an LLM. Every fact in the output points at the file and line it came from, so you can check it.

It reads Go, Python, TypeScript and JavaScript, Java and Kotlin, C#, Ruby and PHP. Rust is planned.

- [Install](#install)
- [Quick start](#quick-start)
- [Commands and flags](#commands-and-flags)
- [Supported languages](#supported-languages)
- [What gets scanned](#what-gets-scanned)
- [Using it in CI](#using-it-in-ci)
- [Reading the gaps](#reading-the-gaps)
- [LLM polish (optional)](#llm-polish-optional)
- [Troubleshooting](#troubleshooting)
- [Limits](#limits)
- [Contributing](#contributing)

## Install

### Release binary

Each release has binaries for Linux, macOS and Windows on amd64 and arm64, plus a `checksums.txt`. Pick yours from the [releases page](https://github.com/gaurangomkar/sremap/releases), or on Linux and macOS:

```sh
VERSION=0.2.0
OS=linux      # linux or darwin
ARCH=amd64    # amd64 or arm64
curl -fsSLO "https://github.com/gaurangomkar/sremap/releases/download/v${VERSION}/sremap_${VERSION}_${OS}_${ARCH}.tar.gz"
curl -fsSLO "https://github.com/gaurangomkar/sremap/releases/download/v${VERSION}/checksums.txt"
sha256sum --ignore-missing -c checksums.txt    # on macOS: shasum -a 256 --ignore-missing -c checksums.txt
tar -xzf "sremap_${VERSION}_${OS}_${ARCH}.tar.gz"
sudo mv sremap /usr/local/bin/
sremap version
```

The checksum line should print `sremap_0.2.0_linux_amd64.tar.gz: OK`. If it prints anything else, do not use the file.

On Windows, download `sremap_0.2.0_windows_amd64.zip` (or `_arm64`) and `checksums.txt`, then in PowerShell:

```powershell
(Get-FileHash .\sremap_0.2.0_windows_amd64.zip -Algorithm SHA256).Hash.ToLower()
Select-String sremap_0.2.0_windows_amd64.zip .\checksums.txt
```

The two hashes should match. Unzip it and put `sremap.exe` somewhere on your `PATH`.

The binaries are static (no cgo), so there is nothing else to install.

### go install

With Go 1.23 or newer:

```sh
go install github.com/gaurangomkar/sremap/cmd/sremap@latest
```

This puts `sremap` in `$(go env GOPATH)/bin`. Use `@v0.2.0` instead of `@latest` to pin a version.

### From source

```sh
git clone https://github.com/gaurangomkar/sremap
cd sremap
go build -o sremap ./cmd/sremap
./sremap version
```

## Quick start

Point it at a service:

```sh
sremap scan ./path/to/service
```

It prints a short summary and writes three files to `./sremap-out` (change that with `-o`):

```
$ git clone https://github.com/gaurangomkar/sremap && cd sremap
$ sremap scan examples/python-orders
sremap: scanned 11 files in python-orders (Python 11)
  5 dependencies, 5 endpoints, 2 metrics, 10 config entries, 5 timeouts/retries
  2 gaps (high 0, medium 1, low 0, info 1)
wrote sremap-out/OPERATIONS.md
```

| File | What it is |
|---|---|
| `OPERATIONS.md` | the one to read: a draft runbook, then tables for gaps, entrypoints, endpoints, dependencies, timeouts and retries, configuration, metrics, logging and tracing libraries, and a dependency diagram |
| `inventory.json` | every fact with its `file:line`, for scripts and for diffing between commits |
| `dependencies.mmd` | the dependency diagram on its own, in Mermaid |

Here is part of the runbook from [examples/python-orders](examples/python-orders/sremap-out/OPERATIONS.md):

> ### Is it up?
>
> Hit the liveness route. A failure here means the process is up but unhealthy, or not up at all.
>
> - `curl -fsS http://<host>:<port>/healthz` (`orders/main.py:32`)
>
> ### Dependencies
>
> When requests fail or slow down, check these in turn. Timeouts set in the same file are listed (or in the same package when the file sets none) so you know how long a call can hang.
>
> - **Redis (target from runtime config)** (redis) used in `orders`. Timeouts: `0.5` (`orders/cache.py:5`).
> - **fraud-check.internal** (http) used in `orders/clients`. None in the same file; elsewhere in the package: `3.0` (`orders/clients/payments.py:6`).
> - **asyncpg** (postgres) used in `orders`. Timeouts: `5` (`orders/db.py:14`).

and the gap it leads with:

| Severity | Rule | Finding | Where |
|---|---|---|---|
| medium | `http-client-no-timeout` | requests.post is called without a timeout and this client has no default, so a slow upstream can hang it forever. | `orders/clients/fraud.py:8` |

One fact from `inventory.json`:

```json
{
  "kind": "resilience",
  "category": "timeout",
  "name": "0.5",
  "detail": "redis.asyncio.Redis socket_timeout",
  "attrs": { "field": "socket_timeout" },
  "location": { "file": "orders/cache.py", "line": 5 },
  "package": "orders",
  "confidence": "heuristic",
  "extractor": "python"
}
```

When the repo has a GitHub-style `origin` remote, the citations in `OPERATIONS.md` become links to that line at the current commit. [examples/alertmanager](examples/alertmanager/OPERATIONS.md) shows what that looks like on a real project (prometheus/alertmanager). There is one small example service per language in [examples/](examples).

## Commands and flags

```
$ sremap help
sremap builds an operational map of a service from its source code.

Usage:
  sremap scan [flags] [path]   scan path (default ".") and write the report
  sremap languages             list the languages and files sremap reads
  sremap version               print the version

Scan flags:
  -exclude value
    	glob of paths or directory names to skip, repeatable or comma separated
  -fail-on string
    	exit with status 3 if there is a gap of this severity or worse: high, medium, low or info
  -include-generated
    	also scan generated files
  -include-tests
    	also scan test files (_test.go, test_*.py, *.spec.ts, src/test/, spec/ and so on)
  -link-base string
    	URL prefix for citations (default: <origin>/blob/<HEAD> when the repo has a GitHub-style remote)
  -llm string
    	polish runbook prose with an LLM: none, openai, anthropic or ollama (default "none")
  -model string
    	model name for --llm (each provider has a default)
  -o string
    	short for -out (default "sremap-out")
  -out string
    	directory to write inventory.json, OPERATIONS.md and dependencies.mmd (default "sremap-out")
  -q	do not print the summary
  -workers int
    	files to parse in parallel (default: number of CPUs)
```

Flags work with one dash or two (`-o` and `--out` are the same), and can go before or after the path. Some examples:

```sh
sremap scan .                                     # current directory, output in ./sremap-out
sremap scan -o docs/ops ./services/billing        # write somewhere else
sremap scan --exclude examples,internal/mock .    # skip directories
sremap scan --link-base https://git.example.com/team/repo/src/main .
sremap scan --fail-on high -q .                   # for CI, see below
sremap languages                                  # what gets read
```

Exit status: 0 on success, 1 if the scan failed (for example the path does not exist), 2 for bad flags, and 3 when `--fail-on` matched a gap.

## Supported languages

`sremap languages` prints the same list with the exact file patterns.

| Language | Files | Dependencies | Timeouts and retries | Config | Metrics and telemetry | Endpoints and health |
|---|---|---|---|---|---|---|
| Go | `*.go` | net/http, gRPC, database/sql (driver picks the store), pgx, go-redis, mongo, gocql, Kafka (kafka-go, sarama, confluent, franz-go), NATS, AMQP, Pub/Sub, AWS SDK v2, SMTP | client, transport, server and dialer timeouts, `context.WithTimeout`, cenkalti/backoff, retry-go, retryablehttp, gobreaker, hystrix, `rate.NewLimiter` | `os.Getenv`, `flag`, pflag, kingpin, viper, env struct tags, feature flag SDKs | Prometheus, OpenTelemetry, expvar, slog, zap, zerolog, logrus | net/http mux, chi, gorilla/mux, gin, echo, gRPC services and health, pprof |
| Python | `*.py` | requests, httpx, aiohttp, urllib3, psycopg, asyncpg, SQLAlchemy, PyMySQL, redis-py, pymongo, motor, Celery, kombu, pika, aio-pika, Kafka clients, boto3, Google Cloud, Elasticsearch | client timeouts, tenacity, backoff, stamina, retrying, urllib3 Retry, pybreaker | `os.environ`, `os.getenv`, pydantic-settings, Dynaconf, django-environ, python-decouple, dotenv, feature flag SDKs | prometheus_client, OpenTelemetry, statsd, Datadog, Sentry, logging, structlog, loguru | Flask, FastAPI, Starlette, Django, aiohttp, Sanic, gRPC |
| TypeScript, JavaScript | `*.ts *.tsx *.mts *.cts *.js *.jsx *.mjs *.cjs` | fetch, axios, got, ky, undici, superagent, pg, postgres.js, mysql2, Prisma, TypeORM, Sequelize, Knex, Drizzle, ioredis, node-redis, MongoDB, Mongoose, KafkaJS, amqplib, BullMQ, NATS, AWS SDK v2 and v3, Google Cloud, Nodemailer, grpc-js | client timeouts, `AbortSignal.timeout`, axios-retry, p-retry, async-retry, cockatiel, opossum, Bottleneck, express-rate-limit | `process.env`, dotenv, convict, envalid, node-config, Nest config, t3-env, feature flag SDKs | prom-client, OpenTelemetry, hot-shots, Datadog, Sentry, pino, winston, bunyan, morgan | Express, Fastify, Koa, Hono, hapi, NestJS, gRPC |
| Java, Kotlin | `*.java *.kt *.kts`, Spring `application*.properties`/`.yml`, `pom.xml`, `build.gradle(.kts)` | java.net.http, OkHttp, Apache HttpClient, RestTemplate, RestClient, WebClient, Feign, Retrofit, Ktor client, JDBC, HikariCP, JPA, jOOQ, Jedis, Lettuce, Redisson, MongoDB, Kafka, Spring Kafka, RabbitMQ, Spring AMQP, NATS, AWS SDK v1 and v2, Google Cloud, JavaMail, grpc-java | client timeouts, Spring Boot timeout properties, resilience4j, Spring Retry, Failsafe, Bucket4j | `System.getenv`, `@Value`, Spring properties, Typesafe Config, dotenv-java, feature flag SDKs | Micrometer, Prometheus client, OpenTelemetry, Brave, Datadog, Sentry, SLF4J, Logback, Log4j 2 | Spring MVC and WebFlux, JAX-RS, Ktor, Micronaut, Spring Boot Actuator, gRPC |
| C# | `*.cs`, `appsettings*.json` | HttpClient and typed clients, Refit, RestSharp, Flurl, Npgsql, SqlClient, MySqlConnector, StackExchange.Redis, MongoDB, Confluent.Kafka, RabbitMQ.Client, MassTransit, Azure Service Bus, NATS, AWS SDK, Google Cloud, MailKit, gRPC | `HttpClient.Timeout`, gRPC deadlines, Polly, Microsoft.Extensions.Http.Resilience, ASP.NET Core rate limiting | `IConfiguration`, options pattern, env vars, appsettings connection strings (host only), DotNetEnv, Feature Management, feature flag SDKs | System.Diagnostics.Metrics, prometheus-net, App.Metrics, OpenTelemetry, Sentry, Microsoft.Extensions.Logging, Serilog, NLog, log4net | minimal APIs, controller attributes, `MapHealthChecks`, `MapGrpcService` |
| Ruby | `*.rb`, `Gemfile`, `config.ru` | Faraday, HTTParty, Net::HTTP, rest-client, Excon, Typhoeus, http.rb, pg, mysql2, Sequel, redis-rb, MongoDB, Mongoid, Dalli, Sidekiq, Resque, GoodJob, Bunny, Sneakers, Kafka gems, AWS SDK, Google Cloud, Elasticsearch, gRPC | client timeouts, Retriable, Circuitbox, Semian, Stoplight, Rack::Attack | `ENV[]`, `ENV.fetch` with defaults, dotenv, Figaro, Flipper, LaunchDarkly | prometheus-client, Yabeda, statsd-instrument, OpenTelemetry, Datadog, New Relic, Sentry, Logger, Lograge, Semantic Logger | Rails routes (namespaces, scopes, resources), Sinatra, Grape, Rack apps |
| PHP | `*.php` | Guzzle, Symfony HttpClient, Laravel HTTP client, PDO, Doctrine, Laravel database and `config/database.php`, Predis, Laravel Redis, MongoDB, php-amqplib, php-rdkafka, Laravel queue, Symfony Messenger, AWS SDK, Google Cloud, Elasticsearch, gRPC, curl | Guzzle, curl and Symfony timeouts, Laravel and Symfony rate limiting | `getenv`, `$_ENV`, `env()`, `config()`, phpdotenv, Laravel Pennant, feature flag SDKs | prometheus_client_php, StatsD, OpenTelemetry, Datadog, Sentry, Monolog, PSR-3, Laravel logging | Laravel routes and groups, Symfony route attributes, Slim, gRPC |
| Rust | | planned, see [#13](https://github.com/gaurangomkar/sremap/issues/13) | | | | |

Facts found through a known API are marked `declared`. Facts matched on names (most router calls, for example) are marked `heuristic`, and `OPERATIONS.md` says so next to them.

Code is parsed with tree-sitter grammars compiled into the binary, so a URL inside a comment or a string that only looks like a call does not turn into a finding.

Connection strings are never copied into the output. sremap records the driver or host, and any user and password in a URL is replaced with `REDACTED`.

## What gets scanned

There is no config file. Everything is controlled by flags.

Always skipped:

- hidden directories and directories starting with `_`
- `vendor`, `node_modules`, `third_party`, `testdata`, `bower_components`
- build output and caches: `dist`, `target`, `obj`, `bin`, `__pycache__`, `venv`, `site-packages`, `_output`
- files larger than 2 MB (they are listed as a scan warning)

Skipped unless you ask for them:

- test files, with `--include-tests`. Each language has its own idea of a test: `_test.go`, `test_*.py` and `tests/`, `*.spec.ts` and `__tests__/`, `src/test/`, `*.Tests` projects, `spec/` and `*_spec.rb`, `*Test.php` and `tests/`.
- generated files, with `--include-generated`. A file counts as generated when it has a standard header such as `Code generated ... DO NOT EDIT`, `@generated` or `<auto-generated>`. The report says how many were skipped.

To skip more, use `--exclude`. Each pattern is matched against the path relative to the root and against every directory name, so `--exclude ui` skips any directory called `ui`, and `--exclude 'internal/mock/*'` skips one path. Repeat the flag or separate patterns with commas.

## Using it in CI

A GitHub Actions job that fails the build on high severity gaps and keeps the report as an artifact:

```yaml
name: sremap
on: [pull_request]

jobs:
  sremap:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v7
      - uses: actions/setup-go@v7
        with:
          go-version: stable
      - run: go install github.com/gaurangomkar/sremap/cmd/sremap@v0.2.0
      - run: sremap scan --fail-on high .
      - uses: actions/upload-artifact@v7
        if: always()
        with:
          name: sremap
          path: sremap-out
```

Start with `--fail-on high` and tighten it to `medium` once the existing gaps are fixed. On other CI systems, download the release binary as shown in [Install](#install) and run the same command; anything other than exit status 0 means stop.

Another option is to commit `OPERATIONS.md` and `inventory.json` to the repo and regenerate them in CI. A diff of `inventory.json` in a pull request shows when someone adds a dependency, drops a timeout or renames a metric.

## Reading the gaps

A gap is something an on-call engineer would want to know is missing. Each one has a rule id, a severity and a location, so you can look at the line and decide.

Per file:

| Rule | Severity | Means |
|---|---|---|
| `http-client-no-timeout` | medium (low for clients that may get a default elsewhere) | an HTTP call or client with no timeout, so a slow upstream can hang it |
| `default-http-client` | medium | Go code using `http.DefaultClient` or `http.Get`, which never time out |
| `http-server-no-read-timeout`, `listen-without-timeouts` | medium | a Go HTTP server without read timeouts, open to slow clients |
| `tls-verify-disabled` | medium | certificate checks turned off |
| `debug-mode-enabled` | medium | Django `DEBUG = True` or a Flask app run with `debug=True` |
| `actuator-exposes-sensitive` | medium | Spring Boot Actuator exposing every endpoint over HTTP |
| `plaintext-grpc` | low | a gRPC client or server without TLS |
| `sql-pool-defaults` | low | a Go `sql.DB` with no pool limits set |
| `pprof-on-default-mux` | low | `net/http/pprof` imported, which adds `/debug/pprof/` to the default mux |

Across the whole repo:

| Rule | Severity | Means |
|---|---|---|
| `no-health-endpoint` | high | no liveness or health route was found |
| `no-metrics` | medium | no metrics library or metric was found |
| `no-timeouts` | medium | not a single timeout anywhere |
| `no-readiness-endpoint` | low | a health route but no separate readiness route |
| `no-retry-or-breaker` | low | no retry, backoff or circuit breaker library |
| `no-tracing` | info | no tracing library |
| `no-logging-library` | info | no logging library, so it may be printing to stdout by hand |

Some gaps will be wrong for your service. A timeout set in a shared wrapper sremap does not follow, a health check served by a sidecar, or a frontend `fetch` in the same repo are common cases. Treat the list as questions to answer, not as a score. If a gap keeps coming back for something that is fine, `--exclude` the code it comes from or open an issue with a small sample.

## LLM polish (optional)

You do not need this. With `--llm` set, sremap sends each runbook section it already wrote to a model and asks for clearer wording. The model never sees your code, only the generated text. If the rewrite adds or drops a citation, or adds a code span that was not in the input, sremap keeps its own text and prints a warning. If the model cannot be reached, every section is kept as generated and the scan still succeeds.

| Provider | Needs | Default model |
|---|---|---|
| `openai` | `OPENAI_API_KEY`, and `OPENAI_BASE_URL` for compatible servers such as vLLM, LM Studio or OpenRouter | `gpt-4.1-mini` |
| `anthropic` | `ANTHROPIC_API_KEY` | `claude-sonnet-4-5` |
| `ollama` | a running Ollama, with `OLLAMA_HOST` if it is not on localhost | `llama3.1` |

```sh
OPENAI_API_KEY=... sremap scan --llm openai --model gpt-4.1 .
```

## Troubleshooting

**"no supported source files found"**. Nothing under the path matched a supported language, or it was all skipped. Run `sremap languages` to see what is read, check you are not inside an always-skipped directory such as `dist` or `vendor`, and try `--include-tests` or `--include-generated` if the code lives there.

**A dependency shows as "(target from runtime config)"**. The host comes from an env var, a config file or a variable sremap cannot follow. When it can see the env var it says so, for example `PostgreSQL (host from DB_HOST)`. Look at the cited line to find where the value comes from.

**A dependency or gap is wrong**. Rows marked heuristic were matched on names. Check the line it cites. If it is code you do not care about, such as a bundled frontend, examples or mocks, use `--exclude`. Otherwise please open an issue with a small sample.

**Something you expected is missing**. The library may not be covered yet, or the call goes through your own wrapper, which sremap does not follow. See [Limits](#limits). Adding a library is usually a one-line change, see [CONTRIBUTING.md](CONTRIBUTING.md).

**Citations are not links**. Links are built from a GitHub-style `origin` remote. For other hosts, pass `--link-base` with the URL prefix for a file at the commit you want.

**Large repos**. sremap parses files in parallel and sets a 256 MiB soft memory limit unless `GOMEMLIMIT` is set. The VS Code repo (about 11,000 TypeScript files) takes around 7 seconds. If memory is tight, lower `--workers`. If it is slow, `--exclude` directories you do not need.

**`--llm` exits with status 2**. The provider's API key variable is not set. See [LLM polish](#llm-polish-optional).

## Limits

This is static analysis without type checking, so it has blind spots:

- Calls through your own wrappers are not followed. Alertmanager's integrations (Slack, PagerDuty and so on) all go through one helper, so they show up as a single "HTTP (target from runtime config)" entry.
- Targets that come from config files are mostly shown as runtime targets. Spring `application.yml`, .NET `appsettings.json` and Laravel `config/database.php` are read; Rails `database.yml` and Symfony YAML are not yet.
- Route prefixes set in some places are not applied: Express `app.use("/api", router)`, ASP.NET `MapGroup`, and Grape `prefix` and `version`.
- Route detection that is name-based can pick up false positives on custom types with a `Get` or `Handle` method.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for setup, the layout of the code and how to add a library or a language. Issues labelled [good first issue](https://github.com/gaurangomkar/sremap/labels/good%20first%20issue) are a good place to start, including the [Rust extractor](https://github.com/gaurangomkar/sremap/issues/13).

## License

Apache-2.0, see [LICENSE](LICENSE).
