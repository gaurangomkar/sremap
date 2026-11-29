package javascript

import (
	"regexp"
	"strings"

	"github.com/gaurangomkar/sremap/internal/extract/syntax"
	"github.com/gaurangomkar/sremap/internal/inventory"
)

const (
	dep = inventory.KindDependency
	res = inventory.KindResilience
	cfg = inventory.KindConfig
	tel = inventory.KindTelemetry
)

var (
	P, K, F, R = syntax.P, syntax.K, syntax.F, syntax.R
	Dep, Res   = syntax.Dep, syntax.Res
	Cfg        = syntax.Cfg
	Lis, Ent   = syntax.Lis, syntax.Ent
	Ep, Route  = syntax.Ep, syntax.Route
	Metric     = syntax.Metric
	Flag       = syntax.Flag
	L          = syntax.L
)

var libs = []syntax.Lib{
	L("pg", dep, "postgres", "node-postgres"),
	L("pg-promise", dep, "postgres", "pg-promise"),
	L("postgres", dep, "postgres", "postgres.js"),
	L("mysql", dep, "mysql", "mysql"),
	L("mysql2", dep, "mysql", "mysql2"),
	L("better-sqlite3", dep, "sqlite", "better-sqlite3"),
	L("sqlite3", dep, "sqlite", "sqlite3"),
	L("@prisma/client", dep, "sql", "Prisma"),
	L("typeorm", dep, "sql", "TypeORM"),
	L("sequelize", dep, "sql", "Sequelize"),
	L("knex", dep, "sql", "Knex"),
	L("drizzle-orm", dep, "sql", "Drizzle"),
	L("@mikro-orm/", dep, "sql", "MikroORM"),
	L("mongodb", dep, "mongodb", "MongoDB driver"),
	L("mongoose", dep, "mongodb", "Mongoose"),
	L("redis", dep, "redis", "node-redis"),
	L("ioredis", dep, "redis", "ioredis"),
	L("@upstash/redis", dep, "redis", "Upstash Redis"),
	L("bullmq", dep, "redis", "BullMQ"),
	L("bull", dep, "redis", "Bull"),
	L("memcached", dep, "memcached", "memcached"),
	L("cassandra-driver", dep, "cassandra", "cassandra-driver"),
	L("@elastic/elasticsearch", dep, "elasticsearch", "Elasticsearch client"),
	L("@opensearch-project/opensearch", dep, "elasticsearch", "OpenSearch client"),
	L("kafkajs", dep, "kafka", "KafkaJS"),
	L("@confluentinc/kafka-javascript", dep, "kafka", "Confluent Kafka"),
	L("node-rdkafka", dep, "kafka", "node-rdkafka"),
	L("amqplib", dep, "amqp", "amqplib"),
	L("amqp-connection-manager", dep, "amqp", "amqp-connection-manager"),
	L("nats", dep, "nats", "nats.js"),
	L("@aws-sdk/", dep, "aws", "AWS SDK v3"),
	L("aws-sdk", dep, "aws", "AWS SDK v2"),
	L("@google-cloud/pubsub", dep, "pubsub", "Google Pub/Sub"),
	L("@google-cloud/storage", dep, "gcs", "Google Cloud Storage"),
	L("@azure/service-bus", dep, "queue", "Azure Service Bus"),
	L("@grpc/grpc-js", dep, "grpc", "grpc-js"),
	L("axios", dep, "http", "axios"),
	L("got", dep, "http", "got"),
	L("node-fetch", dep, "http", "node-fetch"),
	L("undici", dep, "http", "undici"),
	L("superagent", dep, "http", "superagent"),
	L("ky", dep, "http", "ky"),
	L("nodemailer", dep, "smtp", "Nodemailer"),

	L("axios-retry", res, "retry", "axios-retry"),
	L("p-retry", res, "retry", "p-retry"),
	L("async-retry", res, "retry", "async-retry"),
	L("cockatiel", res, "retry", "cockatiel"),
	L("opossum", res, "circuit-breaker", "opossum"),
	L("express-rate-limit", res, "rate-limit", "express-rate-limit"),
	L("@nestjs/throttler", res, "rate-limit", "Nest throttler"),
	L("bottleneck", res, "rate-limit", "Bottleneck"),

	L("winston", tel, "logging", "winston"),
	L("pino", tel, "logging", "pino"),
	L("pino-http", tel, "logging", "pino-http"),
	L("bunyan", tel, "logging", "bunyan"),
	L("morgan", tel, "logging", "morgan"),
	L("@opentelemetry/", tel, "tracing", "OpenTelemetry"),
	L("@opentelemetry/api", tel, "tracing", "OpenTelemetry API"),
	L("@opentelemetry/sdk-metrics", tel, "metrics-lib", "OpenTelemetry metrics"),
	L("dd-trace", tel, "tracing", "Datadog dd-trace"),
	L("@sentry/", tel, "error-reporting", "Sentry"),
	L("prom-client", tel, "metrics-lib", "prom-client"),
	L("hot-shots", tel, "metrics-lib", "hot-shots (StatsD)"),
	L("@willsoto/nestjs-prometheus", tel, "metrics-lib", "nestjs-prometheus"),

	L("dotenv", cfg, "config-lib", "dotenv"),
	L("config", cfg, "config-lib", "node-config"),
	L("convict", cfg, "config-lib", "convict"),
	L("envalid", cfg, "config-lib", "envalid"),
	L("@nestjs/config", cfg, "config-lib", "Nest config"),
	L("@t3-oss/env-core", cfg, "config-lib", "t3-env"),
	L("@t3-oss/env-nextjs", cfg, "config-lib", "t3-env"),
	L("launchdarkly-node-server-sdk", cfg, "feature-flag-lib", "LaunchDarkly"),
	L("@launchdarkly/", cfg, "feature-flag-lib", "LaunchDarkly"),
	L("unleash-client", cfg, "feature-flag-lib", "Unleash"),
	L("@openfeature/", cfg, "feature-flag-lib", "OpenFeature"),
	L("@growthbook/growthbook", cfg, "feature-flag-lib", "GrowthBook"),
}

var verbs = []string{"get", "post", "put", "patch", "delete", "head", "options"}

func each(prefix string, names []string) []string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = prefix + n
	}
	return out
}

func plus(a []string, b ...string) []string { return append(append([]string{}, a...), b...) }

var servers = []string{"express", "fastify", "koa", "@koa/router", "koa-router", "hono", "restify", "polka", "@hapi/hapi", "router", "@nestjs/core", "http", "https", "node:http", "node:https", "@hono/node-server"}

// notFunc: the first argument is not a callback, so it can be a port.
func notFunc(_ *syntax.File, c *syntax.Call) bool {
	p := c.Positional()
	if len(p) == 0 {
		return false
	}
	t := strings.TrimSpace(p[0].Text)
	return !strings.HasPrefix(t, "(") && !strings.HasPrefix(t, "function") && !strings.HasPrefix(t, "async")
}

// hasHandler: app.get('/x', handler) rather than client.get('/x'). The
// last argument has to look like a handler: a function, or a name.
func hasHandler(_ *syntax.File, c *syntax.Call) bool {
	p := c.Positional()
	if len(p) < 2 {
		return false
	}
	last := p[len(p)-1]
	switch last.Kind {
	case syntax.Func:
		return true
	case syntax.Ident:
		// a named handler, unless the receiver is plainly a client:
		// client.post('/orders', body)
		return !clientRecv(c)
	case syntax.Other:
		t := last.Text
		return !strings.HasPrefix(t, "req.") && !strings.HasPrefix(t, "request.") && !strings.HasPrefix(t, "ctx.")
	}
	return false
}

// grpcCreds: a client constructor called as new Foo(addr, credentials...).
func grpcCreds(_ *syntax.File, c *syntax.Call) bool {
	p := c.Positional()
	return len(p) >= 2 && p[1].Kind == syntax.CallV && p[1].Call != nil &&
		strings.Contains(p[1].Call.Callee, "credentials.create")
}

// configService: this.config.get('X') and friends on a Nest ConfigService.
func configService(f *syntax.File, c *syntax.Call) bool {
	return c.Recv == nil && strings.Contains(strings.ToLower(c.Callee), "config")
}

const insecureGRPC = "This gRPC connection has no TLS. Fine inside a mesh that adds mTLS, otherwise traffic is readable on the wire."

var rules = []syntax.Rule{
	// outbound HTTP
	Dep("http", "axios", plus(each("axios.", verbs), "^axios", "axios.request")...).N(P(0), F(0, "url")).U().NeedTO(inventory.Low),
	Dep("http", "axios instance", "axios.create").N(F(0, "baseURL")).U().NeedTO(inventory.Low),
	Dep("http", "fetch", "^fetch", "node-fetch", "undici.fetch", "^globalThis.fetch").NoAnn().N(P(0), F(0, "url")).U().NeedTO(inventory.Low),
	Dep("http", "got", plus(each("got.", verbs), "^got")...).N(P(0), F(0, "url")).U(),
	Dep("http", "got instance", "got.extend").N(F(0, "prefixUrl")).U(),
	Dep("http", "undici", "undici.request").N(P(0)).U(),
	Dep("http", "undici pool", "undici.Pool", "undici.Client").N(P(0)).U(),
	Dep("http", "superagent", each("superagent.", verbs)...).N(P(0)).U(),
	Dep("http", "ky", plus(each("ky.", verbs), "^ky")...).N(P(0)).U(),
	Dep("http", "ky instance", "ky.create", "ky.extend").N(F(0, "prefixUrl")).U(),
	Dep("http", "node http", "http.request", "http.get", "https.request", "https.get", "node:http.request", "node:https.request", "node:http.get", "node:https.get").N(P(0), F(0, "hostname|host")).U(),

	// gRPC
	Dep("grpc", "grpc client", "*").OnlyNew().If(grpcCreds).N(P(0)),
	syntax.Gap("plaintext-grpc", inventory.Low, insecureGRPC, "grpc-js.credentials.createInsecure", "@grpc/grpc-js.credentials.createInsecure", "credentials.createInsecure", "@grpc/grpc-js.ServerCredentials.createInsecure", "ServerCredentials.createInsecure"),
	Lis("grpc", "grpc server", "*.bindAsync", "*.bind").I("@grpc/grpc-js").N(P(0)),
	Ep("grpc", "grpc.health.v1.Health", "health", "grpc-health-check.HealthImplementation", "grpc-js-health-check.HealthImplementation"),

	// databases, caches, queues. Connection strings are never shown.
	Dep("postgres", "node-postgres", "pg.Pool", "pg.Client", "pg.default.Pool").N(F(0, "host")),
	Dep("postgres", "postgres.js", "^postgres").N(F(1, "host")),
	Dep("mysql", "MySQL", "mysql.createPool", "mysql.createConnection", "mysql2.createPool", "mysql2.createConnection", "mysql2/promise.createPool", "mysql2/promise.createConnection").N(F(0, "host")),
	Dep("sqlite", "SQLite", "^better-sqlite3", "sqlite3.Database").N(P(0)),
	Dep("sql", "Prisma", "@prisma/client.PrismaClient"),
	Dep("sql", "TypeORM", "typeorm.DataSource", "typeorm.createConnection").N(F(0, "type")).Fmt("TypeORM (%s)"),
	Dep("sql", "Sequelize", "^sequelize", "sequelize.Sequelize").N(F(1, "dialect"), F(0, "dialect")).Fmt("Sequelize (%s)"),
	Dep("sql", "Knex", "^knex").N(F(0, "client")).Fmt("Knex (%s)"),
	Dep("mongodb", "MongoDB", "mongodb.MongoClient", "mongodb.MongoClient.connect"),
	Dep("mongodb", "Mongoose", "mongoose.connect", "mongoose.createConnection"),
	Dep("redis", "Redis", "redis.createClient", "redis.createCluster").N(F(0, "url")).U(),
	Dep("redis", "ioredis", "^ioredis", "ioredis.Redis", "ioredis.Cluster", "ioredis.default").N(F(0, "host")),
	Dep("redis", "BullMQ queue", "bullmq.Queue", "bullmq.Worker", "^bull").N(P(0)).Fmt("BullMQ queue %s"),
	Dep("memcached", "memcached", "^memcached").N(P(0)),
	Dep("cassandra", "Cassandra", "cassandra-driver.Client").N(F(0, "contactPoints")),
	Dep("elasticsearch", "Elasticsearch", "@elastic/elasticsearch.Client", "@opensearch-project/opensearch.Client").N(F(0, "node")).U(),
	Dep("kafka", "Kafka", "kafkajs.Kafka").N(F(0, "brokers")),
	Dep("amqp", "RabbitMQ", "amqplib.connect", "amqplib/callback_api.connect", "amqp-connection-manager.connect").N(P(0)).U(),
	Dep("nats", "NATS", "nats.connect").N(F(0, "servers")).U(),
	Dep("pubsub", "Google Pub/Sub", "@google-cloud/pubsub.PubSub"),
	Dep("gcs", "Google Cloud Storage", "@google-cloud/storage.Storage"),
	Dep("smtp", "SMTP", "nodemailer.createTransport").N(F(0, "host")),

	// timeouts, retries, breakers, rate limits
	Res("timeout", "AbortSignal.timeout", "^AbortSignal.timeout").N(P(0)),
	Res("retry", "axios-retry", "^axios-retry").N(F(1, "retries")),
	Res("retry", "p-retry", "^p-retry").N(F(1, "retries")),
	Res("retry", "async-retry", "^async-retry").N(F(1, "retries")),
	Res("retry", "cockatiel", "cockatiel.retry").N(F(1, "maxAttempts")),
	Res("circuit-breaker", "cockatiel", "cockatiel.circuitBreaker").N(F(1, "halfOpenAfter")),
	Res("timeout", "cockatiel", "cockatiel.timeout").N(P(0)),
	Res("circuit-breaker", "opossum", "^opossum").N(F(1, "errorThresholdPercentage")),
	Res("rate-limit", "express-rate-limit", "^express-rate-limit", "express-rate-limit.rateLimit").N(F(0, "max"), F(0, "limit")),
	Res("rate-limit", "Nest throttler", "@nestjs/throttler.ThrottlerModule.forRoot").N(P(0)),

	// config
	Cfg("config-key", "*.get", "*.getOrThrow").I("@nestjs/config").If(configService).H(),
	Cfg("config-key", "^config.get", "^config.has").I("config"),
	Flag("*.option", "*.requiredOption").I("commander").Det(P(1)).Def(P(2)),
	Flag("*.option").I("yargs").Det(F(1, "describe|description")).Def(F(1, "default")),
	Cfg("feature-flag", "*.variation", "*.boolVariation", "*.stringVariation", "*.numberVariation", "*.jsonVariation", "*.variationDetail").I("launchdarkly-node-server-sdk", "@launchdarkly/").H(),
	Cfg("feature-flag", "*.getBooleanValue", "*.getStringValue", "*.getNumberValue", "*.getObjectValue").I("@openfeature/").H(),
	Cfg("feature-flag", "*.isEnabled").I("unleash-client").H(),
	Cfg("feature-flag", "*.isOn", "*.getFeatureValue").I("@growthbook/growthbook").H(),

	// metrics
	Metric("prometheus", "prom-client.Counter", "prom-client.Gauge", "prom-client.Histogram", "prom-client.Summary").
		N(F(0, "name")).HelpAt(F(0, "help")).LabelsAt(F(0, "labelNames")),
	Metric("prometheus", "@willsoto/nestjs-prometheus.makeCounterProvider", "@willsoto/nestjs-prometheus.makeGaugeProvider", "@willsoto/nestjs-prometheus.makeHistogramProvider", "@willsoto/nestjs-prometheus.makeSummaryProvider").
		N(F(0, "name")).HelpAt(F(0, "help")).LabelsAt(F(0, "labelNames")),
	Metric("otel", "*.createCounter", "*.createHistogram", "*.createUpDownCounter", "*.createGauge", "*.createObservableCounter", "*.createObservableGauge", "*.createObservableUpDownCounter").
		I("@opentelemetry/").HelpAt(F(1, "description")).UnitAt(F(1, "unit")),
	Metric("statsd", "*.increment", "*.timing", "*.histogram", "*.gauge", "*.distribution").I("hot-shots", "node-statsd").H(),
	Ep("metrics", "/metrics", "metrics", "@willsoto/nestjs-prometheus.PrometheusModule.register"),

	// routes
	Route(plus(each("*.", verbs), "*.all")...).NoAnn().I(servers...).If(hasHandler),
	Route("*.route").NoAnn().I("fastify").At(F(0, "url")).VerbFrom(F(0, "method")),
	Route("*.route").NoAnn().I("@hapi/hapi").At(F(0, "path")).VerbFrom(F(0, "method")),
	Route("Get", "Post", "Put", "Patch", "Delete", "Head", "Options", "All").Ann().I("@nestjs/common").At(P(0), F(0, "path")).DefVerb("*"),

	// listeners and entrypoints
	Lis("http", "listen", "*.listen").NoAnn().I(servers...).If(notFunc).N(F(0, "port"), P(0)),
	Lis("http", "hono node server", "@hono/node-server.serve").N(F(0, "port")),
	Ent("app", "^express", "^fastify", "fastify.fastify", "^koa", "hono.Hono", "@nestjs/core.NestFactory.create", "http.createServer", "https.createServer", "node:http.createServer", "@hapi/hapi.server", "^restify.createServer"),
}

var clientNames = regexp.MustCompile(`(?i)(client|http|api|axios|request|session|fetch|cache|store|repo|db|redis|map)$`)

func clientRecv(c *syntax.Call) bool {
	recv := c.Callee[:max(0, strings.LastIndex(c.Callee, "."))]
	if i := strings.LastIndex(recv, "."); i >= 0 {
		recv = recv[i+1:]
	}
	return recv != "" && clientNames.MatchString(recv)
}
