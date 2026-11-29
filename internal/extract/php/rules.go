package php

import (
	"path"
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
	P, K      = syntax.P, syntax.K
	Dep, Res  = syntax.Dep, syntax.Res
	Env, Cfg  = syntax.Env, syntax.Cfg
	Lis, Ent  = syntax.Lis, syntax.Ent
	Ep, Route = syntax.Ep, syntax.Route
	Metric    = syntax.Metric
	Flag      = syntax.Flag
	L         = syntax.L
)

var libs = []syntax.Lib{
	L("GuzzleHttp", dep, "http", "Guzzle"),
	L("Symfony.Component.HttpClient", dep, "http", "Symfony HttpClient"),
	L("Symfony.Contracts.HttpClient", dep, "http", "Symfony HttpClient"),
	L("Illuminate.Support.Facades.Http", dep, "http", "Laravel HTTP client"),
	L("Illuminate.Support.Facades.Redis", dep, "redis", "Laravel Redis"),
	L("Illuminate.Support.Facades.DB", dep, "sql", "Laravel database"),
	L("Illuminate.Support.Facades.Queue", dep, "queue", "Laravel queue"),
	L("Doctrine.DBAL", dep, "sql", "Doctrine DBAL"),
	L("Doctrine.ORM", dep, "sql", "Doctrine ORM"),
	L("Predis", dep, "redis", "Predis"),
	L("MongoDB", dep, "mongodb", "MongoDB driver"),
	L("Elastic.Elasticsearch", dep, "elasticsearch", "elasticsearch-php"),
	L("Elasticsearch", dep, "elasticsearch", "elasticsearch-php"),
	L("PhpAmqpLib", dep, "amqp", "php-amqplib"),
	L("RdKafka", dep, "kafka", "php-rdkafka"),
	L("Aws", dep, "aws", "AWS SDK"),
	L("Google.Cloud", dep, "gcp", "Google Cloud"),
	L("Grpc", dep, "grpc", "grpc"),
	L("Symfony.Component.Messenger", dep, "queue", "Symfony Messenger"),

	L("Symfony.Component.RateLimiter", res, "rate-limit", "Symfony RateLimiter"),
	L("Illuminate.Support.Facades.RateLimiter", res, "rate-limit", "Laravel rate limiting"),

	L("Monolog", tel, "logging", "Monolog"),
	L("Psr.Log", tel, "logging", "PSR-3 logger"),
	L("Illuminate.Support.Facades.Log", tel, "logging", "Laravel logging"),
	L("Illuminate.Foundation.Application", tel, "logging", "Laravel logging (Monolog)"),
	L("Prometheus", tel, "metrics-lib", "prometheus_client_php"),
	L("OpenTelemetry", tel, "tracing", "OpenTelemetry"),
	L("Sentry", tel, "error-reporting", "Sentry"),
	L("DDTrace", tel, "tracing", "Datadog"),
	L("Domnikl.Statsd", tel, "metrics-lib", "statsd-php"),
	L("League.StatsD", tel, "metrics-lib", "league/statsd"),

	L("Dotenv", cfg, "config-lib", "phpdotenv"),
	L("Laravel.Pennant", cfg, "feature-flag-lib", "Laravel Pennant"),
	L("LaunchDarkly", cfg, "feature-flag-lib", "LaunchDarkly"),
	L("Unleash", cfg, "feature-flag-lib", "Unleash"),
}

var verbs = []string{"get", "post", "put", "patch", "delete", "options", "any"}

func pre(prefix string, names []string) []string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = prefix + n
	}
	return out
}

func firstIs(vals ...string) func(*syntax.File, *syntax.Call) bool {
	return func(f *syntax.File, c *syntax.Call) bool {
		s, ok := firstString(f, c)
		if !ok {
			return false
		}
		for _, v := range vals {
			if s == v {
				return true
			}
		}
		return false
	}
}

// hasHandler: $app->get('/x', handler) rather than $client->get('/x').
func hasHandler(_ *syntax.File, c *syntax.Call) bool {
	p := c.Positional()
	if len(p) < 2 {
		return false
	}
	switch last := p[len(p)-1]; last.Kind {
	case syntax.Func, syntax.Ident, syntax.List:
		return true
	case syntax.Str:
		return strings.Contains(last.Str, "@") || strings.Contains(last.Str, ":")
	}
	return false
}

func inPath(s string) func(*syntax.File, *syntax.Call) bool {
	return func(f *syntax.File, _ *syntax.Call) bool { return strings.Contains(f.Path, s) }
}

func notLaravelRoute(_ *syntax.File, c *syntax.Call) bool {
	return !strings.HasPrefix(c.Callee, "Route.")
}

var rules = []syntax.Rule{
	// outbound HTTP
	Dep("http", "Guzzle", "^GuzzleHttp.Client").OnlyNew().N(K("base_uri")).U(),
	Dep("http", "Laravel HTTP client", pre("Http.", []string{"get", "post", "put", "patch", "delete", "baseUrl"})...).N(P(0)).U(),
	Dep("http", "Symfony HttpClient", "HttpClient.createForBaseUri").N(P(0)).U(),
	Dep("http", "Symfony HttpClient", "HttpClient.create", "^Symfony.Component.HttpClient.CurlHttpClient").N(K("base_uri")).U(),
	Dep("http", "curl", "curl_init").N(P(0)).U(),
	Dep("http", "file_get_contents", "file_get_contents").If(urlArg).N(P(0)).U(),
	syntax.Gap("tls-verify-disabled", inventory.Medium, tlsMsg, "Http.withoutVerifying", "*.withoutVerifying"),

	// gRPC
	Dep("grpc", "gRPC client", "*").OnlyNew().If(syntax.HasArg("credentials")).N(P(0)),
	syntax.Gap("plaintext-grpc", inventory.Low, insecureGRPC, "ChannelCredentials.createInsecure", "Grpc.ChannelCredentials.createInsecure"),

	// data stores and queues; DSNs are reduced to driver and host
	Dep("mysql", "mysqli", "^mysqli", "mysqli_connect").N(P(0)),
	Dep("postgres", "PostgreSQL", "pg_connect", "pg_pconnect"),
	Dep("sql", "Doctrine DBAL", "DriverManager.getConnection", "Doctrine.DBAL.DriverManager.getConnection").N(K("host")),
	Dep("redis", "Redis", "^Redis").OnlyNew(),
	Dep("redis", "Redis", "^Predis.Client").OnlyNew().N(K("host"), P(0)).U(),
	Dep("mongodb", "MongoDB", "^MongoDB.Client").OnlyNew(),
	Dep("elasticsearch", "Elasticsearch", "*.setHosts").I("Elastic", "Elasticsearch").N(P(0)),
	Dep("amqp", "RabbitMQ", "^PhpAmqpLib.Connection.AMQPStreamConnection", "^PhpAmqpLib.Connection.AMQPSSLConnection").OnlyNew().N(P(0)),
	Dep("kafka", "Kafka", "*.set").I("RdKafka").If(firstIs("bootstrap.servers", "metadata.broker.list")).N(P(1)),
	Dep("kafka", "Kafka", "*.addBrokers").N(P(0)),
	Dep("queue", "Laravel queue", "*.onQueue").N(P(0)),

	// resilience
	Res("retry", "Laravel retry", "retry").N(P(0)),
	Res("retry", "Symfony RetryableHttpClient", "^Symfony.Component.HttpClient.RetryableHttpClient").OnlyNew().N(P(2)),
	Res("rate-limit", "Laravel rate limiter", "RateLimiter.for").N(P(0)),
	Res("rate-limit", "throttle middleware", "*.middleware", "middleware").If(throttle).N(P(0)),

	// config
	Env("getenv"),
	Env("env").Def(P(1)),
	Cfg("config-key", "config").If(stringFirst).N(P(0)),
	Cfg("config-key", "*.getParameter").I("Symfony").N(P(0)),
	Flag("*.addOption").I("Symfony.Component.Console").Det(P(3)).Def(P(4)),
	Cfg("feature-flag", "Feature.active", "Feature.inactive", "Feature.value").I("Laravel.Pennant").N(P(0)),
	Cfg("feature-flag", "*.variation").I("LaunchDarkly").N(P(0)),
	Cfg("feature-flag", "*.isEnabled").I("Unleash").N(P(0)),

	// metrics
	Metric("prometheus", "*.getOrRegisterCounter", "*.registerCounter", "*.getOrRegisterGauge", "*.registerGauge",
		"*.getOrRegisterHistogram", "*.registerHistogram", "*.getOrRegisterSummary", "*.registerSummary").
		I("Prometheus").NSAt(P(0)).N(P(1)).HelpAt(P(2)).LabelsAt(P(3)),
	Metric("otel", "*.createCounter", "*.createHistogram", "*.createUpDownCounter", "*.createObservableGauge").
		I("OpenTelemetry").UnitAt(P(1)).HelpAt(P(2)),
	Metric("statsd", "*.increment", "*.timing", "*.gauge").I("Domnikl.Statsd", "League.StatsD"),

	// routes
	Route(pre("Route.", verbs)...).NoAnn().LooseP(),
	Route("Route.match").NoAnn().LooseP().At(P(1)).VerbFrom(P(0)),
	Route("Route.resource", "Route.apiResource").NoAnn().LooseP().DefVerb("*"),
	Route(pre("*.", verbs)...).NoAnn().I("Slim", "Laravel.Lumen").If(syntax.And(hasHandler, notLaravelRoute)),
	Route(pre("*.", verbs)...).NoAnn().If(syntax.And(hasHandler, notLaravelRoute, inPath("routes/"))).LooseP(),
	Route("Route").Ann().At(P(0), K("path")).VerbFrom(K("methods")).DefVerb("*"),
	Route("Get", "Post", "Put", "Patch", "Delete").Ann().I("Symfony.Component.Routing").At(P(0), K("path")),
	Ep("http", "health", "health", "*.withRouting").If(syntax.HasArg("health")).N(K("health")),

	// listeners and entrypoints
	Lis("http", "Swoole", "^Swoole.Http.Server", "^OpenSwoole.Http.Server").OnlyNew().N(P(1)),
	Lis("http", "ReactPHP", "^React.Socket.SocketServer").OnlyNew().N(P(0)),
	Ent("app", "AppFactory.create", "Application.configure", "Slim.Factory.AppFactory.create"),
}

const tlsMsg = "Certificate validation is switched off here, so the connection can be intercepted. Fine in a test, risky anywhere else."

const insecureGRPC = "This gRPC client uses insecure channel credentials, so there is no TLS. Fine inside a mesh that adds mTLS, otherwise traffic is readable on the wire."

func urlArg(f *syntax.File, c *syntax.Call) bool {
	s, ok := firstString(f, c)
	return ok && (strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://"))
}

func stringFirst(f *syntax.File, c *syntax.Call) bool {
	s, ok := firstString(f, c)
	return ok && !strings.ContainsAny(s, " /")
}

func throttle(f *syntax.File, c *syntax.Call) bool {
	for _, v := range c.Positional() {
		for _, s := range f.ListStrings(v) {
			if strings.HasPrefix(s, "throttle") {
				return true
			}
		}
	}
	return false
}

func isEntry(p string) bool { return path.Base(p) == "index.php" && strings.Contains(p, "public/") }
