package jvm

import (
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
	P, K, R   = syntax.P, syntax.K, syntax.R
	Ch, ChAll = syntax.Ch, syntax.ChAll
	Dep, Res  = syntax.Dep, syntax.Res
	Env, Cfg  = syntax.Env, syntax.Cfg
	Lis, Ent  = syntax.Lis, syntax.Ent
	Ep, Route = syntax.Ep, syntax.Route
	Metric    = syntax.Metric
	Flag      = syntax.Flag
	L         = syntax.L
)

var libs = []syntax.Lib{
	L("java.sql", dep, "sql", "JDBC"),
	L("javax.sql", dep, "sql", "JDBC"),
	L("org.springframework.jdbc", dep, "sql", "Spring JDBC"),
	L("org.springframework.data.jpa", dep, "sql", "Spring Data JPA"),
	L("jakarta.persistence", dep, "sql", "JPA"),
	L("javax.persistence", dep, "sql", "JPA"),
	L("org.hibernate", dep, "sql", "Hibernate"),
	L("org.jooq", dep, "sql", "jOOQ"),
	L("org.jetbrains.exposed", dep, "sql", "Exposed"),
	L("com.zaxxer.hikari", dep, "sql", "HikariCP"),
	L("org.springframework.data.redis", dep, "redis", "Spring Data Redis"),
	L("io.lettuce", dep, "redis", "Lettuce"),
	L("redis.clients.jedis", dep, "redis", "Jedis"),
	L("org.redisson", dep, "redis", "Redisson"),
	L("org.springframework.data.mongodb", dep, "mongodb", "Spring Data MongoDB"),
	L("com.mongodb", dep, "mongodb", "MongoDB driver"),
	L("com.datastax", dep, "cassandra", "DataStax driver"),
	L("co.elastic.clients", dep, "elasticsearch", "Elasticsearch client"),
	L("org.elasticsearch", dep, "elasticsearch", "Elasticsearch client"),
	L("net.spy.memcached", dep, "memcached", "spymemcached"),
	L("org.springframework.kafka", dep, "kafka", "Spring Kafka"),
	L("org.apache.kafka", dep, "kafka", "Kafka client"),
	L("org.springframework.amqp", dep, "amqp", "Spring AMQP"),
	L("com.rabbitmq", dep, "amqp", "RabbitMQ client"),
	L("io.nats", dep, "nats", "jnats"),
	L("software.amazon.awssdk", dep, "aws", "AWS SDK v2"),
	L("com.amazonaws", dep, "aws", "AWS SDK v1"),
	L("aws.sdk.kotlin", dep, "aws", "AWS SDK for Kotlin"),
	L("com.google.cloud.pubsub", dep, "pubsub", "Google Pub/Sub"),
	L("com.google.cloud.storage", dep, "gcs", "Google Cloud Storage"),
	L("io.grpc", dep, "grpc", "grpc-java"),
	L("okhttp3", dep, "http", "OkHttp"),
	L("org.apache.hc", dep, "http", "Apache HttpClient 5"),
	L("org.apache.http", dep, "http", "Apache HttpClient 4"),
	L("java.net.http", dep, "http", "java.net.http"),
	L("io.ktor.client", dep, "http", "Ktor client"),
	L("feign", dep, "http", "Feign"),
	L("org.springframework.cloud.openfeign", dep, "http", "OpenFeign"),
	L("retrofit2", dep, "http", "Retrofit"),
	L("org.springframework.web.reactive.function.client", dep, "http", "WebClient"),
	L("org.springframework.web.client", dep, "http", "RestTemplate/RestClient"),
	L("jakarta.mail", dep, "smtp", "Jakarta Mail"),
	L("javax.mail", dep, "smtp", "JavaMail"),

	L("io.github.resilience4j", res, "circuit-breaker", "resilience4j"),
	L("io.github.resilience4j.retry", res, "retry", "resilience4j retry"),
	L("io.github.resilience4j.ratelimiter", res, "rate-limit", "resilience4j rate limiter"),
	L("org.springframework.retry", res, "retry", "Spring Retry"),
	L("dev.failsafe", res, "retry", "Failsafe"),
	L("net.jodah.failsafe", res, "retry", "Failsafe"),
	L("io.github.bucket4j", res, "rate-limit", "Bucket4j"),

	L("org.slf4j", tel, "logging", "SLF4J"),
	L("org.apache.logging.log4j", tel, "logging", "Log4j 2"),
	L("ch.qos.logback", tel, "logging", "Logback"),
	L("java.util.logging", tel, "logging", "java.util.logging"),
	L("mu", tel, "logging", "kotlin-logging"),
	L("io.github.oshai.kotlinlogging", tel, "logging", "kotlin-logging"),
	L("io.opentelemetry", tel, "tracing", "OpenTelemetry"),
	L("io.opentelemetry.api.metrics", tel, "metrics-lib", "OpenTelemetry metrics"),
	L("io.micrometer.tracing", tel, "tracing", "Micrometer Tracing"),
	L("brave", tel, "tracing", "Brave"),
	L("datadog.trace", tel, "tracing", "Datadog"),
	L("io.sentry", tel, "error-reporting", "Sentry"),
	L("io.micrometer.core", tel, "metrics-lib", "Micrometer"),
	L("io.prometheus", tel, "metrics-lib", "Prometheus client"),

	L("com.typesafe.config", cfg, "config-lib", "Typesafe Config"),
	L("io.github.cdimascio.dotenv", cfg, "config-lib", "dotenv-java"),
	L("org.springframework.boot.context.properties", cfg, "config-lib", "Spring Boot properties"),
	L("com.launchdarkly", cfg, "feature-flag-lib", "LaunchDarkly"),
	L("io.getunleash", cfg, "feature-flag-lib", "Unleash"),
	L("dev.openfeature", cfg, "feature-flag-lib", "OpenFeature"),
	L("org.togglz", cfg, "feature-flag-lib", "Togglz"),
	L("io.split", cfg, "feature-flag-lib", "Split"),
}

var verbs = []string{"get", "post", "put", "patch", "delete", "head", "options"}

func each(prefix string, names []string) []string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = prefix + n
	}
	return out
}

func upper(names []string) []string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = strings.ToUpper(n)
	}
	return out
}

func title(names []string) []string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = strings.ToUpper(n[:1]) + n[1:]
	}
	return out
}

func noArgs(_ *syntax.File, c *syntax.Call) bool { return len(c.Args) == 0 }

func atLeast(n int) func(*syntax.File, *syntax.Call) bool {
	return func(_ *syntax.File, c *syntax.Call) bool { return len(c.Positional()) >= n }
}

// kafkaBootstrap: props.put(ProducerConfig.BOOTSTRAP_SERVERS_CONFIG, "...").
func kafkaBootstrap(f *syntax.File, c *syntax.Call) bool {
	p := c.Positional()
	if len(p) < 2 {
		return false
	}
	if s, ok := f.String(p[0]); ok {
		return s == "bootstrap.servers"
	}
	return strings.HasSuffix(p[0].Text, "BOOTSTRAP_SERVERS_CONFIG")
}

const insecureGRPC = "usePlaintext() turns TLS off for this gRPC channel. Fine inside a mesh that adds mTLS, otherwise traffic is readable on the wire."

var rules = []syntax.Rule{
	// outbound HTTP
	Dep("http", "RestTemplate", "*.getForObject", "*.getForEntity", "*.postForObject", "*.postForEntity", "*.postForLocation", "*.patchForObject", "*.exchange").
		I("org.springframework.web.client", "org.springframework.web").N(P(0)).U(),
	syntax.Gap("http-client-no-timeout", inventory.Medium, "new RestTemplate() has no connect or read timeout, so a slow upstream can hang the calling thread forever. Build it with RestTemplateBuilder and set timeouts.",
		"org.springframework.web.client.RestTemplate", "^RestTemplate").If(noArgs),
	Dep("http", "WebClient", "org.springframework.web.reactive.function.client.WebClient.builder", "WebClient.builder").N(Ch("baseUrl")).U(),
	Dep("http", "WebClient", "org.springframework.web.reactive.function.client.WebClient.create", "WebClient.create").N(P(0)).U(),
	Dep("http", "RestClient", "org.springframework.web.client.RestClient.builder", "RestClient.builder").N(Ch("baseUrl")).U(),
	Dep("http", "RestClient", "org.springframework.web.client.RestClient.create", "RestClient.create").N(P(0)).U(),
	Dep("http", "java.net.http", "java.net.http.HttpClient.newBuilder", "java.net.http.HttpClient.newHttpClient").NeedTO(inventory.Low),
	Dep("http", "java.net.http", "java.net.http.HttpRequest.newBuilder").N(P(0), Ch("uri")).U(),
	Dep("http", "OkHttp", "okhttp3.Request.Builder").N(Ch("url")).U(),
	Dep("http", "Feign client", "FeignClient").Ann().N(K("url"), K("name"), K("value"), P(0)).U(),
	Dep("http", "Retrofit", "retrofit2.Retrofit.Builder").N(Ch("baseUrl")).U(),
	Dep("http", "Ktor client", "^HttpClient", "io.ktor.client.HttpClient").I("io.ktor.client"),
	Dep("http", "Apache HttpClient", "org.apache.hc.client5.http.impl.classic.HttpClients.createDefault", "org.apache.http.impl.client.HttpClients.createDefault"),

	// gRPC
	Dep("grpc", "grpc channel", "io.grpc.ManagedChannelBuilder.forAddress", "io.grpc.ManagedChannelBuilder.forTarget", "io.grpc.netty.NettyChannelBuilder.forAddress", "io.grpc.netty.NettyChannelBuilder.forTarget", "ManagedChannelBuilder.forAddress", "ManagedChannelBuilder.forTarget").N(P(0)),
	syntax.Gap("plaintext-grpc", inventory.Low, insecureGRPC, "*.usePlaintext").I("io.grpc"),
	Lis("grpc", "grpc server", "io.grpc.ServerBuilder.forPort", "io.grpc.netty.NettyServerBuilder.forPort", "ServerBuilder.forPort", "io.grpc.Grpc.newServerBuilderForPort").N(P(0)),
	Ep("grpc", "grpc.health.v1.Health", "health", "io.grpc.protobuf.services.HealthStatusManager", "io.grpc.services.HealthStatusManager", "HealthStatusManager"),

	// databases, caches, queues
	Dep("redis", "Lettuce", "io.lettuce.core.RedisClient.create", "RedisClient.create").I("io.lettuce").N(P(0)).U(),
	Dep("redis", "Jedis", "redis.clients.jedis.Jedis", "redis.clients.jedis.JedisPooled").N(P(0)),
	Dep("redis", "Jedis pool", "redis.clients.jedis.JedisPool"),
	Dep("redis", "Redisson", "org.redisson.Redisson.create"),
	Dep("mongodb", "MongoDB", "com.mongodb.client.MongoClients.create", "com.mongodb.reactivestreams.client.MongoClients.create", "com.mongodb.kotlin.client.coroutine.MongoClient.create"),
	Dep("cassandra", "Cassandra", "com.datastax.oss.driver.api.core.CqlSession.builder"),
	Dep("kafka", "Kafka", "org.apache.kafka.clients.producer.KafkaProducer", "org.apache.kafka.clients.consumer.KafkaConsumer"),
	Dep("kafka", "Kafka", "^KafkaProducer", "^KafkaConsumer").I("org.apache.kafka"),
	Dep("kafka", "Kafka", "*.put", "*.setProperty").If(kafkaBootstrap).N(P(1)),
	Dep("kafka", "Kafka listener", "KafkaListener").Ann().I("org.springframework.kafka").N(K("topics"), P(0)).Fmt("topic %s"),
	Dep("amqp", "RabbitMQ listener", "RabbitListener").Ann().I("org.springframework.amqp").N(K("queues"), P(0)).Fmt("queue %s"),
	Dep("queue", "JMS listener", "JmsListener").Ann().N(K("destination")).Fmt("destination %s"),
	Dep("amqp", "RabbitMQ", "*.setHost").I("com.rabbitmq").N(P(0)),
	Dep("nats", "NATS", "io.nats.client.Nats.connect").N(P(0)).U(),
	Dep("pubsub", "Google Pub/Sub", "com.google.cloud.pubsub.v1.Publisher.newBuilder", "com.google.cloud.pubsub.v1.Subscriber.newBuilder").N(P(0)),
	Dep("smtp", "SMTP", "*.setHost").I("org.springframework.mail").N(P(0)),

	// resilience
	Res("retry", "resilience4j", "io.github.resilience4j.retry.annotation.Retry", "Retry").Ann().I("io.github.resilience4j").N(K("name")),
	Res("circuit-breaker", "resilience4j", "io.github.resilience4j.circuitbreaker.annotation.CircuitBreaker", "CircuitBreaker").Ann().I("io.github.resilience4j").N(K("name")),
	Res("rate-limit", "resilience4j", "RateLimiter").Ann().I("io.github.resilience4j").N(K("name")),
	Res("timeout", "resilience4j", "TimeLimiter").Ann().I("io.github.resilience4j").N(K("name")),
	Res("circuit-breaker", "resilience4j bulkhead", "Bulkhead").Ann().I("io.github.resilience4j").N(K("name")),
	Res("retry", "Spring Retry", "Retryable").Ann().I("org.springframework.retry").N(K("maxAttempts"), K("retryFor"), K("value")),
	Res("retry", "resilience4j", "io.github.resilience4j.retry.RetryConfig.custom", "RetryConfig.custom").N(Ch("maxAttempts")),
	Res("circuit-breaker", "resilience4j", "io.github.resilience4j.circuitbreaker.CircuitBreakerConfig.custom", "CircuitBreakerConfig.custom").N(Ch("failureRateThreshold")),
	Res("timeout", "resilience4j", "io.github.resilience4j.timelimiter.TimeLimiterConfig.custom", "TimeLimiterConfig.custom").N(Ch("timeoutDuration")),
	Res("circuit-breaker", "resilience4j", "io.github.resilience4j.circuitbreaker.CircuitBreaker.ofDefaults", "io.github.resilience4j.circuitbreaker.CircuitBreaker.of").N(P(0)),
	Res("retry", "resilience4j", "io.github.resilience4j.retry.Retry.ofDefaults", "io.github.resilience4j.retry.Retry.of").N(P(0)),
	Res("retry", "Ktor HttpRequestRetry", "^HttpRequestRetry").I("io.ktor"),

	// config
	Env("java.lang.System.getenv", "System.getenv"),
	Cfg("config-key", "System.getProperty", "java.lang.System.getProperty").Def(P(1)),
	Cfg("config-key", "*.getProperty", "*.getRequiredProperty").I("org.springframework").Def(P(1)).H(),
	Cfg("config-key", "ConfigurationProperties").Ann().N(K("prefix"), K("value"), P(0)).Fmt("%s.*"),
	Cfg("config-key", "*.getString", "*.getInt", "*.getLong", "*.getBoolean", "*.getDuration", "*.getConfig").I("com.typesafe.config").H(),
	Flag("Option").Ann().I("picocli").N(K("names")).Def(K("defaultValue")).Det(K("description")),
	Flag("^option").I("com.github.ajalt.clikt").EnvAt(K("envvar")).Det(K("help")).Def(Ch("default")),
	Cfg("feature-flag", "*.boolVariation", "*.stringVariation", "*.intVariation", "*.doubleVariation", "*.jsonValueVariation").I("com.launchdarkly").H(),
	Cfg("feature-flag", "*.getBooleanValue", "*.getStringValue", "*.getIntegerValue", "*.getDoubleValue", "*.getObjectValue").I("dev.openfeature").H(),
	Cfg("feature-flag", "*.isEnabled").I("io.getunleash").H(),

	// metrics
	Metric("micrometer", "io.micrometer.core.instrument.Counter.builder", "io.micrometer.core.instrument.Timer.builder", "io.micrometer.core.instrument.Gauge.builder", "io.micrometer.core.instrument.DistributionSummary.builder", "io.micrometer.core.instrument.LongTaskTimer.builder").
		HelpAt(Ch("description")).LabelsAt(syntax.ChKeys("tag")).UnitAt(Ch("baseUnit")),
	Metric("micrometer", "Counter.builder", "Timer.builder", "Gauge.builder", "DistributionSummary.builder", "LongTaskTimer.builder").I("io.micrometer.core").
		HelpAt(Ch("description")).LabelsAt(syntax.ChKeys("tag")).UnitAt(Ch("baseUnit")),
	Metric("micrometer", "*.counter", "*.timer", "*.gauge", "*.summary").I("io.micrometer.core").If(atLeast(1)).H(),
	Metric("micrometer", "Timed", "Counted").Ann().I("io.micrometer").N(K("value"), P(0)).HelpAt(K("description")),
	Metric("prometheus", "io.prometheus.client.Counter.build", "io.prometheus.client.Gauge.build", "io.prometheus.client.Histogram.build", "io.prometheus.client.Summary.build",
		"io.prometheus.metrics.core.metrics.Counter.builder", "io.prometheus.metrics.core.metrics.Gauge.builder", "io.prometheus.metrics.core.metrics.Histogram.builder", "io.prometheus.metrics.core.metrics.Summary.builder").
		N(Ch("name"), P(0)).HelpAt(Ch("help"), P(1)).LabelsAt(ChAll("labelNames")),
	Metric("otel", "*.counterBuilder", "*.histogramBuilder", "*.gaugeBuilder", "*.upDownCounterBuilder").I("io.opentelemetry").HelpAt(Ch("setDescription")).UnitAt(Ch("setUnit")),

	// routes
	Route("GetMapping", "PostMapping", "PutMapping", "DeleteMapping", "PatchMapping").Ann().At(P(0), K("value"), K("path")),
	Route("RequestMapping").Ann().At(P(0), K("value"), K("path")).VerbFrom(K("method")).DefVerb("*"),
	Route(upper(verbs)...).Ann().I("javax.ws.rs", "jakarta.ws.rs"),
	Route(title(verbs)...).Ann().I("io.micronaut.http").At(P(0), K("value"), K("uri")),
	Route(append(each("^", verbs), each("io.ktor.server.routing.", verbs)...)...).I("io.ktor"),
	Route(each("*.", verbs)...).I("io.javalin", "io.vertx").If(atLeast(1)),
	Route(each("^", verbs)...).I("spark"),
	Route(append(upper(each("^", verbs)), upper(each("*.", verbs))...)...).I("org.springframework.web.reactive.function.server", "org.springframework.web.servlet.function"),

	// listeners and entrypoints
	Lis("http", "Ktor", "^embeddedServer", "io.ktor.server.engine.embeddedServer").N(K("port")),
	Lis("http", "Javalin", "*.start").I("io.javalin").N(P(0)),
	Lis("http", "Vert.x", "*.listen").I("io.vertx").N(P(0)),
	Lis("http", "JDK HttpServer", "com.sun.net.httpserver.HttpServer.create").N(P(0)),
	Ent("app", "SpringBootApplication", "MicronautApplication", "QuarkusMain").Ann(),
	Ent("app", "io.micronaut.runtime.Micronaut.run", "org.springframework.boot.runApplication", "^runApplication"),
}
