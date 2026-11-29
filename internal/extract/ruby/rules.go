package ruby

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

// libs are keyed by both the require path and the constant, because
// Rails autoloads gems and code rarely requires them by name.
func both(req, constant string, k inventory.Kind, cat, label string) []syntax.Lib {
	return []syntax.Lib{L(req, k, cat, label), L(constant, k, cat, label)}
}

var libs = concat(
	both("faraday", "Faraday", dep, "http", "Faraday"),
	both("httparty", "HTTParty", dep, "http", "HTTParty"),
	both("net/http", "Net::HTTP", dep, "http", "Net::HTTP"),
	both("rest-client", "RestClient", dep, "http", "rest-client"),
	both("excon", "Excon", dep, "http", "Excon"),
	both("typhoeus", "Typhoeus", dep, "http", "Typhoeus"),
	both("http", "HTTP", dep, "http", "http.rb"),
	both("pg", "PG", dep, "postgres", "pg"),
	both("mysql2", "Mysql2", dep, "mysql", "mysql2"),
	both("sequel", "Sequel", dep, "sql", "Sequel"),
	both("redis", "Redis", dep, "redis", "redis-rb"),
	both("mongo", "Mongo", dep, "mongodb", "MongoDB driver"),
	both("mongoid", "Mongoid", dep, "mongodb", "Mongoid"),
	both("dalli", "Dalli", dep, "memcached", "Dalli"),
	both("elasticsearch", "Elasticsearch", dep, "elasticsearch", "elasticsearch-ruby"),
	both("opensearch-ruby", "OpenSearch", dep, "elasticsearch", "opensearch-ruby"),
	both("sidekiq", "Sidekiq", dep, "queue", "Sidekiq"),
	both("resque", "Resque", dep, "queue", "Resque"),
	both("good_job", "GoodJob", dep, "queue", "GoodJob"),
	both("bunny", "Bunny", dep, "amqp", "Bunny"),
	both("sneakers", "Sneakers", dep, "amqp", "Sneakers"),
	both("ruby-kafka", "Kafka", dep, "kafka", "ruby-kafka"),
	both("rdkafka", "Rdkafka", dep, "kafka", "rdkafka"),
	both("waterdrop", "WaterDrop", dep, "kafka", "WaterDrop"),
	both("karafka", "Karafka", dep, "kafka", "Karafka"),
	both("aws-sdk", "Aws", dep, "aws", "AWS SDK"),
	both("google-cloud", "Google::Cloud", dep, "gcp", "Google Cloud"),
	both("grpc", "GRPC", dep, "grpc", "grpc"),

	both("retriable", "Retriable", res, "retry", "Retriable"),
	both("semian", "Semian", res, "circuit-breaker", "Semian"),
	both("circuitbox", "Circuitbox", res, "circuit-breaker", "Circuitbox"),
	both("stoplight", "Stoplight", res, "circuit-breaker", "Stoplight"),
	both("rack-attack", "Rack::Attack", res, "rate-limit", "Rack::Attack"),
	both("rack-timeout", "Rack::Timeout", res, "timeout", "Rack::Timeout"),

	both("prometheus-client", "Prometheus", tel, "metrics-lib", "prometheus-client"),
	both("yabeda", "Yabeda", tel, "metrics-lib", "Yabeda"),
	both("statsd-instrument", "StatsD", tel, "metrics-lib", "statsd-instrument"),
	both("opentelemetry", "OpenTelemetry", tel, "tracing", "OpenTelemetry"),
	both("sentry-ruby", "Sentry", tel, "error-reporting", "Sentry"),
	both("datadog", "Datadog", tel, "tracing", "Datadog"),
	both("ddtrace", "Datadog", tel, "tracing", "Datadog"),
	both("newrelic_rpm", "NewRelic", tel, "tracing", "New Relic"),
	both("semantic_logger", "SemanticLogger", tel, "logging", "Semantic Logger"),
	both("lograge", "Lograge", tel, "logging", "Lograge"),
	both("logger", "Logger", tel, "logging", "Logger"),

	both("dotenv", "Dotenv", cfg, "config-lib", "dotenv"),
	both("figaro", "Figaro", cfg, "config-lib", "Figaro"),
	both("flipper", "Flipper", cfg, "feature-flag-lib", "Flipper"),
	both("launchdarkly-server-sdk", "LaunchDarkly", cfg, "feature-flag-lib", "LaunchDarkly"),
)

func concat(ls ...[]syntax.Lib) []syntax.Lib {
	var out []syntax.Lib
	for _, l := range ls {
		out = append(out, l...)
	}
	return out
}

var verbs = []string{"get", "post", "put", "patch", "delete", "head", "options"}

func up(names []string, prefix string) []string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = prefix + n
	}
	return out
}

// railsRoutes: inside config/routes.rb or a routes.draw block.
func railsRoutes(f *syntax.File, _ *syntax.Call) bool {
	if strings.Contains(f.Path, "config/routes") {
		return true
	}
	for _, n := range f.Stack {
		if f.Type(n) == "call" && f.Text(f.Field(n, "method")) == "draw" {
			return true
		}
	}
	return false
}

func railsHealth(f *syntax.File, c *syntax.Call) bool {
	for _, a := range c.Args {
		if a.Key == "to" {
			s, _ := f.String(a.Val)
			return s == "rails/health#show"
		}
	}
	return false
}

func not(w func(*syntax.File, *syntax.Call) bool) func(*syntax.File, *syntax.Call) bool {
	return func(f *syntax.File, c *syntax.Call) bool { return !w(f, c) }
}

func and(ws ...func(*syntax.File, *syntax.Call) bool) func(*syntax.File, *syntax.Call) bool {
	return func(f *syntax.File, c *syntax.Call) bool {
		for _, w := range ws {
			if !w(f, c) {
				return false
			}
		}
		return true
	}
}

// withBlock: get '/x' do ... end, the Sinatra and Grape form.
func withBlock(_ *syntax.File, c *syntax.Call) bool {
	p := c.Positional()
	return len(p) > 0 && p[len(p)-1].Kind == syntax.Func
}

func firstSym(name string) func(*syntax.File, *syntax.Call) bool {
	return func(f *syntax.File, c *syntax.Call) bool {
		s, ok := firstString(f, c)
		return ok && s == name
	}
}

func inFile(base string) func(*syntax.File, *syntax.Call) bool {
	return func(f *syntax.File, _ *syntax.Call) bool { return path.Base(f.Path) == base }
}

func argMentions(s string) func(*syntax.File, *syntax.Call) bool {
	return func(_ *syntax.File, c *syntax.Call) bool {
		for _, a := range c.Args {
			if strings.Contains(a.Val.Text, s) {
				return true
			}
		}
		return false
	}
}

var rules = []syntax.Rule{
	// outbound HTTP
	Dep("http", "Faraday", "^Faraday").OnlyNew().N(K("url"), P(0)).U(),
	syntax.Gap("http-client-no-timeout", inventory.Low, faradayMsg, "^Faraday").OnlyNew().If(noTimeout),
	Dep("http", "Faraday", up(verbs, "Faraday.")...).N(P(0)).U(),
	Dep("http", "HTTParty", up(verbs, "HTTParty.")...).N(P(0)).U(),
	Dep("http", "HTTParty", "base_uri").I("httparty", "HTTParty").N(P(0)).U(),
	Dep("http", "Net::HTTP", "Net.HTTP.get", "Net.HTTP.get_response", "Net.HTTP.post", "Net.HTTP.post_form", "Net.HTTP.start").If(notLocal).N(P(0)).U(),
	Dep("http", "Net::HTTP", "^Net.HTTP").OnlyNew().N(P(0)),
	Dep("http", "rest-client", up(verbs, "RestClient.")...).N(P(0)).U(),
	Dep("http", "Excon", "^Excon", "Excon.get", "Excon.post").N(P(0)).U(),
	Dep("http", "http.rb", up(verbs, "HTTP.")...).I("http", "HTTP").N(P(0)).U(),

	// gRPC
	Dep("grpc", "gRPC stub", "Stub").OnlyNew().N(P(0)),
	Lis("grpc", "gRPC server", "*.add_http2_port").I("grpc", "GRPC").N(P(0)),

	// data stores and queues; connection strings are never shown
	Dep("postgres", "PostgreSQL", "PG.connect", "^PG.Connection", "PG.Connection.open").N(K("host")),
	Dep("mysql", "MySQL", "^Mysql2.Client").N(K("host")),
	Dep("sql", "Sequel", "Sequel.connect", "Sequel.postgres", "Sequel.mysql2", "Sequel.sqlite"),
	Dep("redis", "Redis", "^Redis", "Redis.new").N(K("host")),
	Dep("redis", "Redis", "RedisClient.config", "RedisClient.new").N(K("host")),
	Dep("mongodb", "MongoDB", "^Mongo.Client"),
	Dep("memcached", "Memcached", "^Dalli.Client").N(P(0)),
	Dep("elasticsearch", "Elasticsearch", "^Elasticsearch.Client", "^OpenSearch.Client").N(K("url"), K("host")).U(),
	Dep("amqp", "RabbitMQ", "^Bunny", "Bunny.new").N(K("host"), P(0)).U(),
	Dep("kafka", "Kafka", "^Kafka", "Kafka.new").N(K("seed_brokers"), P(0)),
	Dep("kafka", "Kafka", "^Rdkafka.Config").N(K("bootstrap.servers")),
	Dep("queue", "Sidekiq (Redis)", "Sidekiq.configure_server", "Sidekiq.configure_client"),
	Dep("queue", "Sidekiq job", "include").If(argMentions("Sidekiq::")),
	Dep("queue", "Sidekiq", "sidekiq_options").N(K("queue")),

	// resilience
	Res("retry", "Faraday retry", "*.request").If(firstSym("retry")).N(K("max")),
	Res("retry", "Retriable", "Retriable.retriable", "retriable").N(K("tries")),
	Res("retry", "ActiveJob retry_on", "retry_on").N(K("attempts")),
	Res("circuit-breaker", "Circuitbox", "Circuitbox.circuit").N(P(0)),
	Res("circuit-breaker", "Stoplight", "Stoplight").N(P(0)),
	Res("circuit-breaker", "Semian", "Semian.register").N(P(0)),
	Res("rate-limit", "Rack::Attack", "Rack.Attack.throttle").N(P(0)),
	Res("timeout", "Rack::Timeout", "use").If(argMentions("Rack::Timeout")).N(K("service_timeout")),
	Res("timeout", "HTTParty", "default_timeout").I("httparty", "HTTParty").N(P(0)),

	// config
	Env("ENV.fetch").Def(P(1)),
	Flag("option", "method_option", "class_option").I("thor", "Thor").Def(K("default")).Det(K("desc")),
	Cfg("feature-flag", "Flipper.enabled?", "Flipper.enable", "*.enabled?").I("flipper", "Flipper"),
	Cfg("feature-flag", "*.variation").I("launchdarkly-server-sdk", "LaunchDarkly"),

	// metrics
	Metric("prometheus", "^Prometheus.Client.Counter", "^Prometheus.Client.Gauge", "^Prometheus.Client.Histogram", "^Prometheus.Client.Summary").
		HelpAt(K("docstring")).LabelsAt(K("labels")),
	Metric("prometheus", "*.counter", "*.gauge", "*.histogram", "*.summary").I("prometheus-client", "Prometheus").
		If(not(isYabeda)).HelpAt(K("docstring")).LabelsAt(K("labels")),
	Metric("yabeda", "counter", "gauge", "histogram", "summary").I("yabeda", "Yabeda").HelpAt(K("comment")).LabelsAt(K("tags")).UnitAt(K("unit")),
	Metric("otel", "*.create_counter", "*.create_histogram", "*.create_up_down_counter", "*.create_observable_gauge").
		UnitAt(K("unit")).HelpAt(K("description")),
	Metric("statsd", "StatsD.increment", "StatsD.measure", "StatsD.gauge", "StatsD.histogram", "StatsD.distribution"),
	Ep("metrics", "/metrics", "metrics", "use").If(argMentions("Exporter")),

	// routes
	Route(up(verbs, "")...).NoAnn().If(and(railsRoutes, railsHealth)).LooseP().RoleIs("health"),
	Route(append(up(verbs, ""), "match")...).NoAnn().If(and(railsRoutes, not(railsHealth))).LooseP().DefVerb("*"),
	Route("resources", "resource").NoAnn().If(railsRoutes).LooseP().DefVerb("*"),
	Route(up(verbs, "")...).NoAnn().I("sinatra", "Sinatra").If(and(withBlock, not(railsRoutes))),
	Route(up(verbs, "")...).NoAnn().I("grape", "Grape::API").If(and(withBlock, not(railsRoutes))).LooseP(),
	Ep("http", "/health_check", "health", "health_check_routes"),
	Ep("http", "OkComputer", "health", "mount").If(argMentions("OkComputer")).N(K("at")),

	// listeners and entrypoints
	Lis("http", "Puma", "port").If(inFile("puma.rb")).N(P(0)),
	Lis("http", "Puma", "bind").If(inFile("puma.rb")).N(P(0)),
	Lis("http", "Sinatra", "set").If(firstSym("port")).N(P(1)),
	Ent("rack", "run").If(inFile("config.ru")),
}

func isYabeda(f *syntax.File, _ *syntax.Call) bool {
	return f.HasImport("Yabeda") || f.HasImport("yabeda")
}

// notLocal skips Net::HTTP.get(uri) where uri is a local variable; the
// URI(...) call that built it is reported where it is written.
func notLocal(_ *syntax.File, c *syntax.Call) bool {
	p := c.Positional()
	return len(p) == 0 || p[0].Kind != syntax.Ident || (p[0].Str != "" && p[0].Str[0] >= 'A' && p[0].Str[0] <= 'Z')
}

const faradayMsg = "This Faraday connection sets no timeout, so it falls back to the adapter default (60 seconds with Net::HTTP). That is a long time for a request to hang."

// noTimeout: no timeout in the arguments or anywhere in the setup block.
func noTimeout(f *syntax.File, c *syntax.Call) bool {
	for _, a := range c.Args {
		if strings.Contains(strings.ToLower(f.Text(a.Val.Node)), "timeout") {
			return false
		}
	}
	return true
}
