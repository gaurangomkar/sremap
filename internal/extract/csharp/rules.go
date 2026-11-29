package csharp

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
	P, K, F   = syntax.P, syntax.K, syntax.F
	Dep, Res  = syntax.Dep, syntax.Res
	Env, Cfg  = syntax.Env, syntax.Cfg
	Lis, Ent  = syntax.Lis, syntax.Ent
	Ep, Route = syntax.Ep, syntax.Route
	Metric    = syntax.Metric
	Flag      = syntax.Flag
	L         = syntax.L
)

var libs = []syntax.Lib{
	L("Npgsql", dep, "postgres", "Npgsql"),
	L("Microsoft.Data.SqlClient", dep, "sql", "SqlClient"),
	L("System.Data.SqlClient", dep, "sql", "SqlClient"),
	L("MySqlConnector", dep, "mysql", "MySqlConnector"),
	L("MySql.Data", dep, "mysql", "MySql.Data"),
	L("Microsoft.Data.Sqlite", dep, "sqlite", "Microsoft.Data.Sqlite"),
	L("StackExchange.Redis", dep, "redis", "StackExchange.Redis"),
	L("MongoDB.Driver", dep, "mongodb", "MongoDB driver"),
	L("Cassandra", dep, "cassandra", "DataStax driver"),
	L("Elastic.Clients.Elasticsearch", dep, "elasticsearch", "Elasticsearch client"),
	L("Nest", dep, "elasticsearch", "NEST"),
	L("Confluent.Kafka", dep, "kafka", "Confluent.Kafka"),
	L("RabbitMQ.Client", dep, "amqp", "RabbitMQ.Client"),
	L("MassTransit", dep, "queue", "MassTransit"),
	L("Azure.Messaging.ServiceBus", dep, "queue", "Azure Service Bus"),
	L("NATS.Client", dep, "nats", "NATS client"),
	L("NATS.Net", dep, "nats", "NATS client"),
	L("Amazon", dep, "aws", "AWS SDK"),
	L("Google.Cloud.PubSub", dep, "pubsub", "Google Pub/Sub"),
	L("Google.Cloud.Storage", dep, "gcs", "Google Cloud Storage"),
	L("Grpc.Net.Client", dep, "grpc", "grpc-dotnet"),
	L("Grpc.Core", dep, "grpc", "Grpc.Core"),
	L("RestSharp", dep, "http", "RestSharp"),
	L("Refit", dep, "http", "Refit"),
	L("Flurl.Http", dep, "http", "Flurl"),
	L("MailKit", dep, "smtp", "MailKit"),

	L("Polly", res, "retry", "Polly"),
	L("Microsoft.Extensions.Http.Resilience", res, "retry", "Microsoft.Extensions.Http.Resilience"),
	L("Microsoft.Extensions.Resilience", res, "retry", "Microsoft.Extensions.Resilience"),
	L("Microsoft.AspNetCore.RateLimiting", res, "rate-limit", "ASP.NET Core rate limiting"),
	L("System.Threading.RateLimiting", res, "rate-limit", "System.Threading.RateLimiting"),

	L("Serilog", tel, "logging", "Serilog"),
	L("NLog", tel, "logging", "NLog"),
	L("log4net", tel, "logging", "log4net"),
	L("Microsoft.Extensions.Logging", tel, "logging", "Microsoft.Extensions.Logging"),
	L("OpenTelemetry", tel, "tracing", "OpenTelemetry"),
	L("Sentry", tel, "error-reporting", "Sentry"),
	L("Prometheus", tel, "metrics-lib", "prometheus-net"),
	L("System.Diagnostics.Metrics", tel, "metrics-lib", "System.Diagnostics.Metrics"),
	L("App.Metrics", tel, "metrics-lib", "App.Metrics"),

	L("Microsoft.Extensions.Configuration", cfg, "config-lib", "Microsoft.Extensions.Configuration"),
	L("Microsoft.Extensions.Options", cfg, "config-lib", "Options pattern"),
	L("DotNetEnv", cfg, "config-lib", "DotNetEnv"),
	L("Microsoft.FeatureManagement", cfg, "feature-flag-lib", "Feature Management"),
	L("LaunchDarkly", cfg, "feature-flag-lib", "LaunchDarkly"),
	L("Unleash", cfg, "feature-flag-lib", "Unleash"),
	L("OpenFeature", cfg, "feature-flag-lib", "OpenFeature"),
}

var verbs = []string{"Get", "Post", "Put", "Delete", "Patch"}

func each(prefix string, names []string) []string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = prefix + n
	}
	return out
}

// plainHTTP: a gRPC address that is http:// rather than https://.
func plainHTTP(f *syntax.File, c *syntax.Call) bool {
	p := c.Positional()
	if len(p) == 0 {
		return false
	}
	s, ok := f.String(p[0])
	return ok && strings.HasPrefix(s, "http://")
}

func notPrometheusNet(_ *syntax.File, c *syntax.Call) bool {
	return !strings.HasPrefix(c.Callee, "Metrics.")
}

const insecureGRPC = "This gRPC channel uses http://, so there is no TLS. Fine inside a mesh that adds mTLS, otherwise traffic is readable on the wire."

var rules = []syntax.Rule{
	// outbound HTTP
	Dep("http", "HttpClient factory", "*.AddHttpClient").N(K("TypeArg"), P(0)).Fmt("HttpClient %s"),
	Dep("http", "HttpClient", "^HttpClient", "System.Net.Http.HttpClient").OnlyNew().If(syntax.HasArg("BaseAddress")).N(K("BaseAddress")).U(),
	Dep("http", "Refit", "Refit.RestService.For", "RestService.For").N(P(0)).U(),
	Dep("http", "RestSharp", "^RestClient", "RestSharp.RestClient").I("RestSharp").N(P(0), K("BaseUrl")).U(),

	// gRPC
	Dep("grpc", "grpc channel", "Grpc.Net.Client.GrpcChannel.ForAddress", "GrpcChannel.ForAddress").N(P(0)).U(),
	syntax.Gap("plaintext-grpc", inventory.Low, insecureGRPC, "Grpc.Net.Client.GrpcChannel.ForAddress", "GrpcChannel.ForAddress").If(plainHTTP),
	Dep("grpc", "grpc client", "*.AddGrpcClient"),
	Ep("grpc", "gRPC service", "", "*.MapGrpcService"),
	Ep("grpc", "grpc.health.v1.Health", "health", "*.MapGrpcHealthChecksService"),

	Res("timeout", "gRPC deadline", "*").If(syntax.HasArg("deadline")).N(K("deadline")),

	// data stores and queues; connection strings are never shown
	Dep("postgres", "Npgsql", "^NpgsqlConnection", "Npgsql.NpgsqlConnection", "NpgsqlDataSource.Create", "*.UseNpgsql", "*.AddNpgsqlDataSource"),
	Dep("sql", "SQL Server", "^SqlConnection", "*.UseSqlServer"),
	Dep("mysql", "MySQL", "^MySqlConnection", "*.UseMySql", "*.UseMySQL"),
	Dep("sqlite", "SQLite", "^SqliteConnection", "*.UseSqlite"),
	Dep("mongodb", "MongoDB", "^MongoClient", "MongoDB.Driver.MongoClient").I("MongoDB.Driver"),
	Dep("redis", "Redis", "ConnectionMultiplexer.Connect", "ConnectionMultiplexer.ConnectAsync", "*.AddStackExchangeRedisCache"),
	Dep("elasticsearch", "Elasticsearch", "^ElasticsearchClient", "^ElasticClient").N(P(0)).U(),
	Dep("kafka", "Kafka", "^ProducerConfig", "^ConsumerConfig", "^AdminClientConfig").I("Confluent.Kafka").N(K("BootstrapServers")),
	Dep("amqp", "RabbitMQ", "^ConnectionFactory").I("RabbitMQ.Client").N(K("HostName"), K("Uri")).U(),
	Dep("amqp", "RabbitMQ (MassTransit)", "*.UsingRabbitMq"),
	Dep("queue", "Azure Service Bus", "^ServiceBusClient", "*.UsingAzureServiceBus"),
	Dep("smtp", "SMTP", "^SmtpClient").N(P(0), K("Host")),

	// resilience
	Res("rate-limit", "ASP.NET Core rate limiting", "*.AddRateLimiter", "*.AddFixedWindowLimiter", "*.AddSlidingWindowLimiter", "*.AddTokenBucketLimiter", "*.AddConcurrencyLimiter").N(P(0)),

	// config
	Env("Environment.GetEnvironmentVariable", "System.Environment.GetEnvironmentVariable", "^GetEnvironmentVariable"),
	Cfg("config-key", "*.GetValue", "*.GetSection", "*.GetRequiredSection").If(configRecv).H(),
	Cfg("config-key", "*.GetConnectionString").Fmt("ConnectionStrings:%s"),
	Flag("^Option").OnlyNew().I("System.CommandLine").Det(P(1), K("description")),
	Flag("Option").Ann().I("CommandLine").N(P(1), P(0)).Def(K("Default")).Det(K("HelpText")),
	Cfg("feature-flag", "*.IsEnabledAsync", "*.IsEnabled").I("Microsoft.FeatureManagement").H(),
	Cfg("feature-flag", "FeatureGate").Ann().I("Microsoft.FeatureManagement"),
	Cfg("feature-flag", "*.BoolVariation", "*.StringVariation", "*.IntVariation", "*.BoolVariationAsync").I("LaunchDarkly").H(),
	Cfg("feature-flag", "*.GetBooleanValueAsync", "*.GetStringValueAsync").I("OpenFeature").H(),

	// metrics
	Metric("prometheus", "Metrics.CreateCounter", "Metrics.CreateGauge", "Metrics.CreateHistogram", "Metrics.CreateSummary", "Prometheus.Metrics.CreateCounter", "Prometheus.Metrics.CreateGauge", "Prometheus.Metrics.CreateHistogram", "Prometheus.Metrics.CreateSummary").
		I("Prometheus").HelpAt(P(1)).LabelsAt(F(2, "LabelNames"), P(2)),
	Metric("otel", "*.CreateCounter", "*.CreateHistogram", "*.CreateUpDownCounter", "*.CreateGauge", "*.CreateObservableGauge", "*.CreateObservableCounter", "*.CreateObservableUpDownCounter").
		I("System.Diagnostics.Metrics").If(notPrometheusNet).UnitAt(P(1), K("unit")).HelpAt(P(2), K("description")),
	Ep("metrics", "/metrics", "metrics", "*.MapMetrics", "*.UseMetricServer", "*.MapPrometheusScrapingEndpoint").N(P(0)),

	// routes
	Route(each("*.Map", verbs)...).NoAnn(),
	Route("*.MapMethods").NoAnn().VerbFrom(P(1)),
	Route("*.MapHealthChecks").NoAnn().Verb("GET").RoleIs("health?"),
	Route("HttpGet", "HttpPost", "HttpPut", "HttpDelete", "HttpPatch", "HttpHead", "HttpOptions").Ann().At(P(0), K("Template")),
	Route("Route").Ann().At(P(0), K("Template")).DefVerb("*"),

	// listeners and entrypoints
	Lis("http", "Kestrel", "*.Run", "*.RunAsync").If(urlArg).N(P(0)),
	Lis("http", "Kestrel", "*.UseUrls").N(P(0)),
	Lis("http", "Kestrel", "*.ListenAnyIP", "*.ListenLocalhost").N(P(0)),
	Lis("http", "Kestrel", "*.Listen").If(kestrelListen).N(P(1)),
	Ent("app", "WebApplication.CreateBuilder", "WebApplication.CreateSlimBuilder", "WebApplication.Create", "Host.CreateDefaultBuilder", "Host.CreateApplicationBuilder", "WebHost.CreateDefaultBuilder"),
}

var urlRe = regexp.MustCompile(`^https?://`)

func urlArg(f *syntax.File, c *syntax.Call) bool {
	p := c.Positional()
	if len(p) == 0 {
		return false
	}
	s, ok := f.String(p[0])
	return ok && urlRe.MatchString(s)
}

func kestrelListen(_ *syntax.File, c *syntax.Call) bool {
	p := c.Positional()
	return len(p) >= 2 && strings.Contains(p[0].Text, "IPAddress")
}

func configRecv(_ *syntax.File, c *syntax.Call) bool {
	return strings.Contains(strings.ToLower(c.Callee), "config")
}
