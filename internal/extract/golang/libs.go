package golang

import (
	"sort"
	"strings"

	"github.com/gaurangomkar/sremap/internal/inventory"
)

// lib describes a library whose import alone is worth reporting, for example
// a database driver that is only imported for its side effects.
type lib struct {
	kind     inventory.Kind
	category string
	name     string
}

// libs is keyed by import path prefix. The longest matching prefix wins.
var libs = map[string]lib{
	// databases and caches
	"github.com/lib/pq":                    {inventory.KindDependency, "postgres", "PostgreSQL (lib/pq)"},
	"github.com/jackc/pgx":                 {inventory.KindDependency, "postgres", "PostgreSQL (pgx)"},
	"github.com/go-sql-driver/mysql":       {inventory.KindDependency, "mysql", "MySQL (go-sql-driver)"},
	"github.com/mattn/go-sqlite3":          {inventory.KindDependency, "sqlite", "SQLite (go-sqlite3)"},
	"modernc.org/sqlite":                   {inventory.KindDependency, "sqlite", "SQLite (modernc)"},
	"github.com/microsoft/go-mssqldb":      {inventory.KindDependency, "mssql", "SQL Server (go-mssqldb)"},
	"go.mongodb.org/mongo-driver":          {inventory.KindDependency, "mongodb", "MongoDB"},
	"github.com/redis/go-redis":            {inventory.KindDependency, "redis", "Redis (go-redis)"},
	"github.com/go-redis/redis":            {inventory.KindDependency, "redis", "Redis (go-redis)"},
	"github.com/gomodule/redigo":           {inventory.KindDependency, "redis", "Redis (redigo)"},
	"github.com/bradfitz/gomemcache":       {inventory.KindDependency, "memcached", "Memcached"},
	"github.com/gocql/gocql":               {inventory.KindDependency, "cassandra", "Cassandra (gocql)"},
	"github.com/elastic/go-elasticsearch":  {inventory.KindDependency, "elasticsearch", "Elasticsearch"},
	"go.etcd.io/etcd/client":               {inventory.KindDependency, "etcd", "etcd"},
	"github.com/hashicorp/consul/api":      {inventory.KindDependency, "consul", "Consul"},
	"gorm.io/gorm":                         {inventory.KindDependency, "sql", "GORM"},
	"github.com/jmoiron/sqlx":              {inventory.KindDependency, "sql", "sqlx"},
	"cloud.google.com/go/spanner":          {inventory.KindDependency, "spanner", "Cloud Spanner"},
	"cloud.google.com/go/bigquery":         {inventory.KindDependency, "bigquery", "BigQuery"},
	"cloud.google.com/go/storage":          {inventory.KindDependency, "gcs", "Google Cloud Storage"},
	"github.com/aws/aws-sdk-go-v2/service": {inventory.KindDependency, "aws", "AWS SDK v2"},
	"github.com/aws/aws-sdk-go/service":    {inventory.KindDependency, "aws", "AWS SDK v1"},

	// queues and streams
	"github.com/segmentio/kafka-go":              {inventory.KindDependency, "kafka", "Kafka (kafka-go)"},
	"github.com/IBM/sarama":                      {inventory.KindDependency, "kafka", "Kafka (sarama)"},
	"github.com/Shopify/sarama":                  {inventory.KindDependency, "kafka", "Kafka (sarama)"},
	"github.com/confluentinc/confluent-kafka-go": {inventory.KindDependency, "kafka", "Kafka (confluent-kafka-go)"},
	"github.com/twmb/franz-go":                   {inventory.KindDependency, "kafka", "Kafka (franz-go)"},
	"github.com/nats-io/nats.go":                 {inventory.KindDependency, "nats", "NATS"},
	"github.com/rabbitmq/amqp091-go":             {inventory.KindDependency, "amqp", "RabbitMQ (amqp091-go)"},
	"github.com/streadway/amqp":                  {inventory.KindDependency, "amqp", "RabbitMQ (streadway/amqp)"},
	"cloud.google.com/go/pubsub":                 {inventory.KindDependency, "pubsub", "Google Pub/Sub"},
	"github.com/apache/pulsar-client-go":         {inventory.KindDependency, "pulsar", "Pulsar"},

	// retries, breakers, rate limits
	"github.com/cenkalti/backoff":                                        {inventory.KindResilience, "retry", "cenkalti/backoff"},
	"github.com/avast/retry-go":                                          {inventory.KindResilience, "retry", "avast/retry-go"},
	"github.com/sethvargo/go-retry":                                      {inventory.KindResilience, "retry", "sethvargo/go-retry"},
	"github.com/hashicorp/go-retryablehttp":                              {inventory.KindResilience, "retry", "hashicorp/go-retryablehttp"},
	"github.com/sony/gobreaker":                                          {inventory.KindResilience, "circuit-breaker", "sony/gobreaker"},
	"github.com/afex/hystrix-go":                                         {inventory.KindResilience, "circuit-breaker", "hystrix-go"},
	"github.com/eapache/go-resiliency/breaker":                           {inventory.KindResilience, "circuit-breaker", "go-resiliency/breaker"},
	"github.com/eapache/go-resiliency/retrier":                           {inventory.KindResilience, "retry", "go-resiliency/retrier"},
	"github.com/mercari/go-circuitbreaker":                               {inventory.KindResilience, "circuit-breaker", "mercari/go-circuitbreaker"},
	"github.com/failsafe-go/failsafe-go":                                 {inventory.KindResilience, "retry", "failsafe-go"},
	"github.com/failsafe-go/failsafe-go/circuitbreaker":                  {inventory.KindResilience, "circuit-breaker", "failsafe-go"},
	"golang.org/x/time/rate":                                             {inventory.KindResilience, "rate-limit", "x/time/rate"},
	"github.com/grpc-ecosystem/go-grpc-middleware/retry":                 {inventory.KindResilience, "retry", "grpc retry middleware"},
	"github.com/grpc-ecosystem/go-grpc-middleware/v2/interceptors/retry": {inventory.KindResilience, "retry", "grpc retry middleware"},

	// config and feature flags
	"github.com/spf13/viper":                   {inventory.KindConfig, "config-lib", "viper"},
	"github.com/kelseyhightower/envconfig":     {inventory.KindConfig, "config-lib", "envconfig"},
	"github.com/caarlos0/env":                  {inventory.KindConfig, "config-lib", "caarlos0/env"},
	"github.com/alecthomas/kingpin":            {inventory.KindConfig, "config-lib", "kingpin"},
	"gopkg.in/alecthomas/kingpin.v2":           {inventory.KindConfig, "config-lib", "kingpin"},
	"github.com/spf13/cobra":                   {inventory.KindConfig, "config-lib", "cobra"},
	"github.com/urfave/cli":                    {inventory.KindConfig, "config-lib", "urfave/cli"},
	"github.com/open-feature/go-sdk":           {inventory.KindConfig, "feature-flag-lib", "OpenFeature"},
	"github.com/launchdarkly/go-server-sdk":    {inventory.KindConfig, "feature-flag-lib", "LaunchDarkly"},
	"gopkg.in/launchdarkly/go-server-sdk.v5":   {inventory.KindConfig, "feature-flag-lib", "LaunchDarkly"},
	"github.com/Unleash/unleash-client-go":     {inventory.KindConfig, "feature-flag-lib", "Unleash"},
	"github.com/flagsmith/flagsmith-go-client": {inventory.KindConfig, "feature-flag-lib", "Flagsmith"},

	// logging
	"log":                                   {inventory.KindTelemetry, "logging", "log (stdlib)"},
	"log/slog":                              {inventory.KindTelemetry, "logging", "log/slog"},
	"go.uber.org/zap":                       {inventory.KindTelemetry, "logging", "zap"},
	"github.com/sirupsen/logrus":            {inventory.KindTelemetry, "logging", "logrus"},
	"github.com/rs/zerolog":                 {inventory.KindTelemetry, "logging", "zerolog"},
	"github.com/go-kit/log":                 {inventory.KindTelemetry, "logging", "go-kit/log"},
	"github.com/go-kit/kit/log":             {inventory.KindTelemetry, "logging", "go-kit/log"},
	"github.com/go-logr/logr":               {inventory.KindTelemetry, "logging", "logr"},
	"k8s.io/klog":                           {inventory.KindTelemetry, "logging", "klog"},
	"github.com/prometheus/common/promslog": {inventory.KindTelemetry, "logging", "promslog"},
	"github.com/prometheus/common/promlog":  {inventory.KindTelemetry, "logging", "promlog"},
	"github.com/charmbracelet/log":          {inventory.KindTelemetry, "logging", "charmbracelet/log"},

	// tracing and error reporting
	"go.opentelemetry.io/otel":                       {inventory.KindTelemetry, "tracing", "OpenTelemetry"},
	"go.opentelemetry.io/otel/metric":                {inventory.KindTelemetry, "metrics-lib", "OpenTelemetry metrics"},
	"go.opentelemetry.io/contrib/instrumentation":    {inventory.KindTelemetry, "tracing", "OpenTelemetry instrumentation"},
	"github.com/opentracing/opentracing-go":          {inventory.KindTelemetry, "tracing", "OpenTracing"},
	"github.com/uber/jaeger-client-go":               {inventory.KindTelemetry, "tracing", "Jaeger client"},
	"go.opencensus.io/trace":                         {inventory.KindTelemetry, "tracing", "OpenCensus"},
	"gopkg.in/DataDog/dd-trace-go.v1":                {inventory.KindTelemetry, "tracing", "Datadog tracer"},
	"github.com/DataDog/dd-trace-go":                 {inventory.KindTelemetry, "tracing", "Datadog tracer"},
	"github.com/getsentry/sentry-go":                 {inventory.KindTelemetry, "error-reporting", "Sentry"},
	"github.com/prometheus/client_golang/prometheus": {inventory.KindTelemetry, "metrics-lib", "Prometheus client_golang"},
	"github.com/DataDog/datadog-go":                  {inventory.KindTelemetry, "metrics-lib", "DogStatsD"},
	"github.com/cactus/go-statsd-client":             {inventory.KindTelemetry, "metrics-lib", "statsd"},
}

var libPrefixes = func() []string {
	var ps []string
	for p := range libs {
		ps = append(ps, p)
	}
	// longest first so the most specific entry wins
	sort.Slice(ps, func(i, j int) bool {
		if len(ps[i]) != len(ps[j]) {
			return len(ps[i]) > len(ps[j])
		}
		return ps[i] < ps[j]
	})
	return ps
}()

func lookupLib(importPath string) (lib, bool) {
	for _, p := range libPrefixes {
		if importPath == p || strings.HasPrefix(importPath, p+"/") {
			return libs[p], true
		}
	}
	return lib{}, false
}

func (fc *fileCtx) importFacts() {
	for _, imp := range fc.file.Imports {
		p := strings.Trim(imp.Path.Value, "`\"")
		l, ok := lookupLib(p)
		if !ok {
			continue
		}
		name := l.name
		if l.category == "aws" {
			// one entry per AWS service, e.g. "AWS SDK v2: sqs"
			name = l.name + ": " + awsService(p)
		}
		if l.name == "OpenTelemetry instrumentation" {
			name = l.name + " (" + guessPkgName(p) + ")"
		}
		fc.add(l.kind, l.category, name, p, imp, inventory.Declared, map[string]string{"source": "import"})
	}
	if fc.paths["net/http/pprof"] {
		for _, imp := range fc.file.Imports {
			if strings.Trim(imp.Path.Value, "`\"") == "net/http/pprof" {
				fc.add(inventory.KindEndpoint, "debug", "/debug/pprof/", "registered on http.DefaultServeMux by importing net/http/pprof", imp, inventory.Declared, map[string]string{"role": "debug"})
				fc.gap("pprof-on-default-mux", inventory.Low,
					"net/http/pprof is imported, which adds /debug/pprof/ to http.DefaultServeMux. Make sure that mux is not exposed publicly.", imp)
			}
		}
	}
}

func awsService(p string) string {
	parts := strings.Split(p, "/")
	for i, s := range parts {
		if s == "service" && i+1 < len(parts) {
			return parts[i+1]
		}
	}
	return parts[len(parts)-1]
}
