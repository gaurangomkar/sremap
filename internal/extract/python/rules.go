package python

import (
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
	Env, Cfg   = syntax.Env, syntax.Cfg
	Lis, Ent   = syntax.Lis, syntax.Ent
	Ep, Route  = syntax.Ep, syntax.Route
	Metric     = syntax.Metric
	Flag       = syntax.Flag
	L          = syntax.L
)

var libs = []syntax.Lib{
	L("psycopg2", dep, "postgres", "psycopg2"),
	L("psycopg", dep, "postgres", "psycopg"),
	L("asyncpg", dep, "postgres", "asyncpg"),
	L("sqlalchemy", dep, "sql", "SQLAlchemy"),
	L("pymysql", dep, "mysql", "PyMySQL"),
	L("mysql.connector", dep, "mysql", "mysql-connector"),
	L("MySQLdb", dep, "mysql", "mysqlclient"),
	L("aiomysql", dep, "mysql", "aiomysql"),
	L("sqlite3", dep, "sqlite", "sqlite3"),
	L("pymongo", dep, "mongodb", "pymongo"),
	L("motor", dep, "mongodb", "motor"),
	L("redis", dep, "redis", "redis-py"),
	L("aioredis", dep, "redis", "aioredis"),
	L("pymemcache", dep, "memcached", "pymemcache"),
	L("cassandra", dep, "cassandra", "cassandra-driver"),
	L("elasticsearch", dep, "elasticsearch", "elasticsearch-py"),
	L("opensearchpy", dep, "elasticsearch", "opensearch-py"),
	L("kafka", dep, "kafka", "kafka-python"),
	L("confluent_kafka", dep, "kafka", "confluent-kafka"),
	L("aiokafka", dep, "kafka", "aiokafka"),
	L("pika", dep, "amqp", "pika"),
	L("aio_pika", dep, "amqp", "aio-pika"),
	L("kombu", dep, "amqp", "kombu"),
	L("celery", dep, "queue", "Celery"),
	L("nats", dep, "nats", "nats-py"),
	L("boto3", dep, "aws", "boto3"),
	L("aiobotocore", dep, "aws", "aiobotocore"),
	L("google.cloud.pubsub", dep, "pubsub", "Google Pub/Sub"),
	L("google.cloud.storage", dep, "gcs", "Google Cloud Storage"),
	L("google.cloud.bigquery", dep, "bigquery", "BigQuery"),
	L("requests", dep, "http", "requests"),
	L("httpx", dep, "http", "httpx"),
	L("aiohttp", dep, "http", "aiohttp"),
	L("urllib3", dep, "http", "urllib3"),

	L("tenacity", res, "retry", "tenacity"),
	L("backoff", res, "retry", "backoff"),
	L("retrying", res, "retry", "retrying"),
	L("stamina", res, "retry", "stamina"),
	L("urllib3.util.retry", res, "retry", "urllib3 Retry"),
	L("pybreaker", res, "circuit-breaker", "pybreaker"),
	L("circuitbreaker", res, "circuit-breaker", "circuitbreaker"),

	L("logging", tel, "logging", "logging (stdlib)"),
	L("structlog", tel, "logging", "structlog"),
	L("loguru", tel, "logging", "loguru"),
	L("opentelemetry", tel, "tracing", "OpenTelemetry"),
	L("opentelemetry.instrumentation", tel, "tracing", "OpenTelemetry instrumentation"),
	L("opentelemetry.metrics", tel, "metrics-lib", "OpenTelemetry metrics"),
	L("ddtrace", tel, "tracing", "Datadog ddtrace"),
	L("sentry_sdk", tel, "error-reporting", "Sentry"),
	L("prometheus_client", tel, "metrics-lib", "prometheus_client"),
	L("statsd", tel, "metrics-lib", "statsd"),
	L("datadog", tel, "metrics-lib", "datadog"),

	L("pydantic_settings", cfg, "config-lib", "pydantic-settings"),
	L("environ", cfg, "config-lib", "django-environ"),
	L("decouple", cfg, "config-lib", "python-decouple"),
	L("dotenv", cfg, "config-lib", "python-dotenv"),
	L("dynaconf", cfg, "config-lib", "Dynaconf"),
	L("ldclient", cfg, "feature-flag-lib", "LaunchDarkly"),
	L("UnleashClient", cfg, "feature-flag-lib", "Unleash"),
	L("openfeature", cfg, "feature-flag-lib", "OpenFeature"),
}

var httpVerbs = []string{"get", "post", "put", "patch", "delete", "head", "options"}

func each(prefix string, names []string) []string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = prefix + n
	}
	return out
}

var webFrameworks = []string{"flask", "fastapi", "starlette", "quart", "sanic", "litestar", "blacksheep"}

var rules = []syntax.Rule{
	// outbound HTTP
	Dep("http", "requests", each("requests.", httpVerbs)...).N(P(0), K("url")).U().NeedTO(inventory.Medium),
	Dep("http", "requests", "requests.request").N(P(1), K("url")).U().NeedTO(inventory.Medium),
	Dep("http", "httpx", each("httpx.", httpVerbs)...).N(P(0), K("url")).U(),
	Dep("http", "httpx", "httpx.request").N(P(1), K("url")).U(),
	Dep("http", "httpx client", "httpx.Client", "httpx.AsyncClient").N(K("base_url")).U(),
	Dep("http", "aiohttp session", "aiohttp.ClientSession").N(K("base_url"), P(0)).U(),
	Dep("http", "urllib", "urllib.request.urlopen").N(P(0), K("url")).U().NeedTO(inventory.Low),

	// gRPC
	Dep("grpc", "grpc channel", "grpc.insecure_channel", "grpc.aio.insecure_channel").N(P(0), K("target")).U().
		WithGap("plaintext-grpc", inventory.Low, "This gRPC channel has no TLS. Fine inside a mesh that adds mTLS, otherwise traffic is readable on the wire."),
	Dep("grpc", "grpc channel", "grpc.secure_channel", "grpc.aio.secure_channel").N(P(0), K("target")).U(),
	Lis("grpc", "grpc server", "*.add_insecure_port").N(P(0)).I("grpc").
		WithGap("plaintext-grpc", inventory.Low, "This gRPC server port has no TLS. Fine inside a mesh that adds mTLS, otherwise traffic is readable on the wire."),
	Lis("grpc", "grpc server", "*.add_secure_port").N(P(0)).I("grpc"),
	Ep("grpc", "grpc.health.v1.Health", "health", "grpc_health.v1.health.HealthServicer", "grpc_health.v1.health.aio.HealthServicer"),

	// databases, caches, queues. Connection strings are never shown.
	Dep("postgres", "psycopg2", "psycopg2.connect", "psycopg2.pool.SimpleConnectionPool", "psycopg2.pool.ThreadedConnectionPool").N(K("host")),
	Dep("postgres", "psycopg", "psycopg.connect", "psycopg.AsyncConnection.connect", "psycopg_pool.ConnectionPool", "psycopg_pool.AsyncConnectionPool"),
	Dep("postgres", "asyncpg", "asyncpg.connect", "asyncpg.create_pool"),
	Dep("mysql", "MySQL", "pymysql.connect", "mysql.connector.connect", "aiomysql.connect", "aiomysql.create_pool", "MySQLdb.connect"),
	Dep("sqlite", "sqlite3", "sqlite3.connect"),
	Dep("sql", "SQLAlchemy engine", "sqlalchemy.create_engine", "sqlalchemy.ext.asyncio.create_async_engine"),
	Dep("mongodb", "MongoDB", "pymongo.MongoClient", "motor.motor_asyncio.AsyncIOMotorClient"),
	Dep("redis", "Redis", "redis.Redis", "redis.StrictRedis", "redis.asyncio.Redis", "redis.cluster.RedisCluster").N(K("host")),
	Dep("redis", "Redis", "redis.from_url", "redis.Redis.from_url", "redis.asyncio.from_url", "redis.asyncio.Redis.from_url"),
	Dep("elasticsearch", "Elasticsearch", "elasticsearch.Elasticsearch", "elasticsearch.AsyncElasticsearch"),
	Dep("cassandra", "Cassandra", "cassandra.cluster.Cluster"),
	Dep("memcached", "memcached", "pymemcache.client.base.Client", "pymemcache.Client"),
	Dep("kafka", "Kafka", "kafka.KafkaProducer", "kafka.KafkaConsumer", "aiokafka.AIOKafkaProducer", "aiokafka.AIOKafkaConsumer").N(K("bootstrap_servers")),
	Dep("kafka", "Kafka", "confluent_kafka.Producer", "confluent_kafka.Consumer").N(F(0, "bootstrap.servers")),
	Dep("amqp", "RabbitMQ", "pika.BlockingConnection", "pika.SelectConnection", "aio_pika.connect", "aio_pika.connect_robust", "kombu.Connection"),
	Dep("queue", "Celery broker", "celery.Celery").N(K("broker")).U(),
	Dep("nats", "NATS", "nats.connect").N(P(0), K("servers")).U(),
	Dep("aws", "AWS", "boto3.client", "boto3.resource", "boto3.session.Session.client").N(P(0), K("service_name")).Fmt("AWS SDK (boto3): %s"),
	Dep("pubsub", "Google Pub/Sub", "google.cloud.pubsub_v1.PublisherClient", "google.cloud.pubsub_v1.SubscriberClient", "google.cloud.pubsub.PublisherClient", "google.cloud.pubsub.SubscriberClient"),
	Dep("smtp", "SMTP", "smtplib.SMTP", "smtplib.SMTP_SSL").N(P(0), K("host")),

	// timeouts, retries, breakers
	Res("timeout", "asyncio.wait_for", "asyncio.wait_for").N(K("timeout"), P(1)),
	Res("timeout", "asyncio.timeout", "asyncio.timeout", "async_timeout.timeout").N(P(0)),
	Res("timeout", "socket default timeout", "socket.setdefaulttimeout").N(P(0)),
	Res("timeout", "aiohttp.ClientTimeout", "aiohttp.ClientTimeout").N(K("total"), K("connect"), K("sock_read")),
	Res("timeout", "httpx.Timeout", "httpx.Timeout").N(P(0), K("timeout"), K("connect")),
	Res("retry", "tenacity", "tenacity.retry").N(K("stop")),
	Res("retry", "backoff", "backoff.on_exception", "backoff.on_predicate").N(K("max_tries"), K("max_time")),
	Res("retry", "urllib3 Retry", "urllib3.util.retry.Retry", "urllib3.util.Retry", "urllib3.Retry", "requests.adapters.Retry", "requests.packages.urllib3.util.retry.Retry").N(K("total"), P(0)),
	Res("retry", "stamina", "stamina.retry").N(K("attempts")),
	Res("circuit-breaker", "pybreaker", "pybreaker.CircuitBreaker").N(K("fail_max")),
	Res("circuit-breaker", "circuitbreaker", "circuitbreaker.circuit").N(K("failure_threshold")),

	// config
	Env("os.getenv", "os.environ.get", "os.environ.setdefault").N(P(0), K("key")).Def(P(1), K("default")),
	Env("decouple.config").Def(K("default")),
	Env("^env", "^env.str", "^env.bool", "^env.int", "^env.float", "^env.list", "^env.url", "^env.db", "^env.json", "^env.path").I("environ").Def(K("default")).H(),
	Flag("*.add_argument").I("argparse").Def(K("default")).Det(K("help")),
	Flag("click.option").Ann().Def(K("default")).Det(K("help")).EnvAt(K("envvar")),
	Cfg("feature-flag", "*.variation", "*.variation_detail").I("ldclient").H(),
	Cfg("feature-flag", "*.get_boolean_value", "*.get_string_value", "*.get_integer_value", "*.get_float_value", "*.get_object_value").I("openfeature").H(),
	Cfg("feature-flag", "*.is_enabled").I("UnleashClient").H(),

	// metrics
	Metric("prometheus", "prometheus_client.Counter", "prometheus_client.Gauge", "prometheus_client.Histogram", "prometheus_client.Summary", "prometheus_client.Info", "prometheus_client.Enum").
		N(P(0), K("name")).HelpAt(P(1), K("documentation")).LabelsAt(P(2), K("labelnames")).NSAt(K("namespace")).SubAt(K("subsystem")).UnitAt(K("unit")),
	Metric("otel", "*.create_counter", "*.create_histogram", "*.create_up_down_counter", "*.create_gauge", "*.create_observable_counter", "*.create_observable_gauge", "*.create_observable_up_down_counter").
		I("opentelemetry").N(P(0), K("name")).HelpAt(K("description")).UnitAt(K("unit")),
	Ep("metrics", "/metrics", "metrics", "prometheus_client.start_http_server", "prometheus_client.make_asgi_app", "prometheus_client.make_wsgi_app"),
	Lis("http", "prometheus_client", "prometheus_client.start_http_server").N(P(0), K("port")),

	// routes
	Route("*.route").Ann().I("flask", "quart", "sanic").VerbFrom(K("methods")).DefVerb("GET"),
	Route(each("*.", httpVerbs)...).Ann().I(webFrameworks...).At(P(0), K("path")),
	Route("*.api_route").Ann().I("fastapi").At(P(0), K("path")).VerbFrom(K("methods")),
	Route("*.websocket").Ann().I("fastapi", "starlette").At(P(0), K("path")).Verb("WS"),
	Route("django.urls.path", "django.urls.re_path", "django.conf.urls.url").LooseP(),
	Route(each("*.add_", httpVerbs)...).I("aiohttp").H(),
	Route("*.add_route").I("aiohttp").At(P(1)).VerbFrom(P(0)).H(),
	Route(each("aiohttp.web.", httpVerbs)...),
	Route("starlette.routing.Route").VerbFrom(K("methods")),

	// listeners and entrypoints
	Lis("http", "uvicorn", "uvicorn.run").N(K("port")),
	Lis("http", "aiohttp", "aiohttp.web.run_app").N(K("port")),
	Lis("http", "http.server", "http.server.HTTPServer", "http.server.ThreadingHTTPServer", "socketserver.TCPServer").N(P(0)),
	Lis("http", "Flask dev server", "*.run").I("flask").If(syntax.HasArg("port", "host", "debug")).N(K("port")),
	Lis("http", "debug", "*.run").I("flask").If(syntax.ArgTrue("debug")).
		WithGap("debug-mode-enabled", inventory.Medium, "app.run(debug=True) turns on the Werkzeug debugger, which lets anyone who can reach it run code. Never ship this."),
	Ent("app", "fastapi.FastAPI", "flask.Flask", "starlette.applications.Starlette", "quart.Quart", "sanic.Sanic", "celery.Celery", "aiohttp.web.Application", "litestar.Litestar"),

	// gaps
	syntax.Gap("tls-verify-disabled", inventory.Medium, "ssl._create_unverified_context turns off certificate checks.", "ssl._create_unverified_context"),
}
