package golang

import (
	"go/ast"
	"net/url"
	"strings"

	"github.com/gaurangomkar/sremap/internal/inventory"
)

// callSpec describes a package-level function worth reporting.
type callSpec struct {
	kind     inventory.Kind
	category string
	label    string // used as the fact name when there is no useful argument
	arg      int    // index of the argument that names the target, -1 for none
	isURL    bool   // the argument is a URL; credentials are redacted
}

// calls is keyed by import path (or path prefix ending in "*") and function.
var calls = map[string]map[string]callSpec{
	"net/http": {
		"Get":                   {inventory.KindDependency, "http", "", 0, true},
		"Head":                  {inventory.KindDependency, "http", "", 0, true},
		"Post":                  {inventory.KindDependency, "http", "", 0, true},
		"PostForm":              {inventory.KindDependency, "http", "", 0, true},
		"NewRequest":            {inventory.KindDependency, "http", "", 1, true},
		"NewRequestWithContext": {inventory.KindDependency, "http", "", 2, true},
		"ListenAndServe":        {inventory.KindListener, "http", "", 0, false},
		"ListenAndServeTLS":     {inventory.KindListener, "https", "", 0, false},
	},
	"google.golang.org/grpc": {
		"Dial":        {inventory.KindDependency, "grpc", "", 0, false},
		"DialContext": {inventory.KindDependency, "grpc", "", 1, false},
		"NewClient":   {inventory.KindDependency, "grpc", "", 0, false},
		"NewServer":   {inventory.KindListener, "grpc", "grpc.NewServer", -1, false},
	},
	"database/sql": {
		// arg 0 is the driver name; the DSN is never printed since it can hold a password.
		"Open": {inventory.KindDependency, "sql", "", 0, false},
	},
	"github.com/jmoiron/sqlx": {
		"Open":        {inventory.KindDependency, "sql", "", 0, false},
		"Connect":     {inventory.KindDependency, "sql", "", 0, false},
		"MustOpen":    {inventory.KindDependency, "sql", "", 0, false},
		"MustConnect": {inventory.KindDependency, "sql", "", 0, false},
	},
	"github.com/jackc/pgx/*": {
		"Connect":       {inventory.KindDependency, "postgres", "PostgreSQL (pgx)", -1, false},
		"ConnectConfig": {inventory.KindDependency, "postgres", "PostgreSQL (pgx)", -1, false},
		"New":           {inventory.KindDependency, "postgres", "PostgreSQL (pgxpool)", -1, false},
		"NewWithConfig": {inventory.KindDependency, "postgres", "PostgreSQL (pgxpool)", -1, false},
	},
	"github.com/redis/go-redis/*": redisCalls,
	"github.com/go-redis/redis/*": redisCalls,
	"go.mongodb.org/mongo-driver/*": {
		"Connect":   {inventory.KindDependency, "mongodb", "MongoDB", -1, false},
		"NewClient": {inventory.KindDependency, "mongodb", "MongoDB", -1, false},
	},
	"github.com/gocql/gocql": {
		"NewCluster": {inventory.KindDependency, "cassandra", "Cassandra", -1, false},
	},
	"github.com/segmentio/kafka-go": {
		"NewReader":  {inventory.KindDependency, "kafka", "Kafka reader", -1, false},
		"NewWriter":  {inventory.KindDependency, "kafka", "Kafka writer", -1, false},
		"Dial":       {inventory.KindDependency, "kafka", "", 1, false},
		"DialLeader": {inventory.KindDependency, "kafka", "", 2, false},
	},
	"github.com/IBM/sarama":     saramaCalls,
	"github.com/Shopify/sarama": saramaCalls,
	"github.com/confluentinc/confluent-kafka-go/*": {
		"NewProducer": {inventory.KindDependency, "kafka", "Kafka producer", -1, false},
		"NewConsumer": {inventory.KindDependency, "kafka", "Kafka consumer", -1, false},
	},
	"github.com/nats-io/nats.go": {
		"Connect": {inventory.KindDependency, "nats", "", 0, true},
	},
	"github.com/rabbitmq/amqp091-go": amqpCalls,
	"github.com/streadway/amqp":      amqpCalls,
	"cloud.google.com/go/pubsub": {
		"NewClient": {inventory.KindDependency, "pubsub", "Google Pub/Sub", -1, false},
	},
	"github.com/prometheus/common/config": {
		"NewClientFromConfig":       {inventory.KindDependency, "http", "HTTP client from config", -1, false},
		"NewRoundTripperFromConfig": {inventory.KindDependency, "http", "HTTP client from config", -1, false},
	},
	"github.com/prometheus/exporter-toolkit/web": {
		"ListenAndServe": {inventory.KindListener, "http", "exporter-toolkit web server", -1, false},
		"Serve":          {inventory.KindListener, "http", "exporter-toolkit web server", -1, false},
	},
	"net": {
		"Dial":        {inventory.KindDependency, "tcp", "", 1, false},
		"DialTimeout": {inventory.KindDependency, "tcp", "", 1, false},
		"Listen":      {inventory.KindListener, "tcp", "", 1, false},
	},
	"net/smtp": {
		"SendMail":  {inventory.KindDependency, "smtp", "", 0, false},
		"Dial":      {inventory.KindDependency, "smtp", "", 0, false},
		"NewClient": {inventory.KindDependency, "smtp", "", 1, false},
	},

	// resilience
	"context": {
		"WithTimeout":      {inventory.KindResilience, "timeout", "", 1, false},
		"WithTimeoutCause": {inventory.KindResilience, "timeout", "", 1, false},
		"WithDeadline":     {inventory.KindResilience, "deadline", "", 1, false},
	},
	"github.com/cenkalti/backoff/*": {
		"Retry":                 {inventory.KindResilience, "retry", "backoff.Retry", -1, false},
		"RetryNotify":           {inventory.KindResilience, "retry", "backoff.RetryNotify", -1, false},
		"NewExponentialBackOff": {inventory.KindResilience, "retry", "exponential backoff", -1, false},
		"NewConstantBackOff":    {inventory.KindResilience, "retry", "constant backoff", -1, false},
		"WithMaxRetries":        {inventory.KindResilience, "retry", "backoff.WithMaxRetries", -1, false},
	},
	"github.com/avast/retry-go/*": {
		"Do": {inventory.KindResilience, "retry", "retry.Do", -1, false},
	},
	"github.com/sethvargo/go-retry": {
		"Do":             {inventory.KindResilience, "retry", "retry.Do", -1, false},
		"NewExponential": {inventory.KindResilience, "retry", "exponential backoff", -1, false},
		"NewFibonacci":   {inventory.KindResilience, "retry", "fibonacci backoff", -1, false},
	},
	"github.com/hashicorp/go-retryablehttp": {
		"NewClient": {inventory.KindResilience, "retry", "retryablehttp client", -1, false},
	},
	"github.com/sony/gobreaker/*": {
		"NewCircuitBreaker":        {inventory.KindResilience, "circuit-breaker", "gobreaker", -1, false},
		"NewTwoStepCircuitBreaker": {inventory.KindResilience, "circuit-breaker", "gobreaker", -1, false},
	},
	"github.com/afex/hystrix-go/hystrix": {
		"ConfigureCommand": {inventory.KindResilience, "circuit-breaker", "", 0, false},
	},
	"github.com/eapache/go-resiliency/breaker": {
		"New": {inventory.KindResilience, "circuit-breaker", "go-resiliency breaker", -1, false},
	},
	"github.com/eapache/go-resiliency/retrier": {
		"New": {inventory.KindResilience, "retry", "go-resiliency retrier", -1, false},
	},
	"golang.org/x/time/rate": {
		"NewLimiter": {inventory.KindResilience, "rate-limit", "", 0, false},
	},
}

var redisCalls = map[string]callSpec{
	"NewClient":          {inventory.KindDependency, "redis", "Redis", -1, false},
	"NewClusterClient":   {inventory.KindDependency, "redis", "Redis cluster", -1, false},
	"NewUniversalClient": {inventory.KindDependency, "redis", "Redis", -1, false},
	"NewFailoverClient":  {inventory.KindDependency, "redis", "Redis sentinel", -1, false},
}

var saramaCalls = map[string]callSpec{
	"NewSyncProducer":  {inventory.KindDependency, "kafka", "Kafka producer", -1, false},
	"NewAsyncProducer": {inventory.KindDependency, "kafka", "Kafka producer", -1, false},
	"NewConsumer":      {inventory.KindDependency, "kafka", "Kafka consumer", -1, false},
	"NewConsumerGroup": {inventory.KindDependency, "kafka", "Kafka consumer group", -1, false},
	"NewClient":        {inventory.KindDependency, "kafka", "Kafka client", -1, false},
}

var amqpCalls = map[string]callSpec{
	"Dial":       {inventory.KindDependency, "amqp", "", 0, true},
	"DialTLS":    {inventory.KindDependency, "amqp", "", 0, true},
	"DialConfig": {inventory.KindDependency, "amqp", "", 0, true},
}

func lookupCall(importPath, fn string) (callSpec, bool) {
	if m, ok := calls[importPath]; ok {
		s, ok := m[fn]
		return s, ok
	}
	for p, m := range calls {
		base := strings.TrimSuffix(p, "/*")
		if base != p && (importPath == base || strings.HasPrefix(importPath, base+"/")) {
			if s, ok := m[fn]; ok {
				return s, true
			}
		}
	}
	return callSpec{}, false
}

// redactURL hides credentials in a URL literal.
func redactURL(s string) string {
	u, err := url.Parse(s)
	if err != nil || u.User == nil {
		return s
	}
	u.User = url.User("REDACTED")
	return u.String()
}

func (fc *fileCtx) callTable(c *ast.CallExpr) {
	p, fn, ok := fc.pkgRef(c.Fun)
	if !ok {
		return
	}
	spec, ok := lookupCall(p, fn)
	if !ok {
		return
	}
	name := spec.label
	detail := guessPkgName(p) + "." + fn
	attrs := map[string]string{"call": detail}
	if spec.arg >= 0 && spec.arg < len(c.Args) {
		a := c.Args[spec.arg]
		if v, ok := fc.strValue(a); ok {
			if spec.isURL {
				v = redactURL(v)
			}
			name = v
		} else if spec.kind == inventory.KindResilience {
			// durations and limits read better without braces
			name = fc.text(a)
		} else {
			name = "{" + fc.text(a) + "}"
			attrs["dynamic"] = "true"
		}
	}
	if name == "" {
		name = detail
	}
	fc.add(spec.kind, spec.category, name, detail, c, inventory.Declared, attrs)

	switch {
	case p == "net/http" && (fn == "Get" || fn == "Head" || fn == "Post" || fn == "PostForm"):
		fc.gap("default-http-client", inventory.Medium,
			"http."+fn+" uses http.DefaultClient, which has no timeout. A slow upstream can hang this call forever.", c)
	case p == "net/http" && (fn == "ListenAndServe" || fn == "ListenAndServeTLS"):
		fc.gap("listen-without-timeouts", inventory.Medium,
			"http."+fn+" starts a server with no read or write timeouts. Use an http.Server with ReadHeaderTimeout set.", c)
	case p == "google.golang.org/grpc" && fn != "NewServer":
		if fc.insecureGRPC(c) {
			fc.gap("plaintext-grpc", inventory.Low,
				"gRPC connection uses insecure (plaintext) credentials.", c)
		}
	case p == "database/sql" || p == "github.com/jmoiron/sqlx":
		if !fc.callsMethod("SetMaxOpenConns", "SetConnMaxLifetime", "SetMaxIdleConns") {
			fc.gap("sql-pool-defaults", inventory.Low,
				"Database handle opened without SetMaxOpenConns or SetConnMaxLifetime in this file. The defaults allow unlimited open connections.", c)
		}
	case p == "net" && fn == "DialTimeout" && len(c.Args) > 2:
		fc.add(inventory.KindResilience, "timeout", fc.text(c.Args[2]), "net.DialTimeout", c, inventory.Declared, nil)
	}
}

// insecureGRPC looks for grpc.WithInsecure() or insecure.NewCredentials() in
// the call's arguments.
func (fc *fileCtx) insecureGRPC(c *ast.CallExpr) bool {
	found := false
	for _, a := range c.Args {
		ast.Inspect(a, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok {
				if p, fn, ok := fc.pkgRef(sel); ok {
					if (p == "google.golang.org/grpc" && fn == "WithInsecure") ||
						(p == "google.golang.org/grpc/credentials/insecure" && fn == "NewCredentials") {
						found = true
					}
				}
			}
			return !found
		})
	}
	return found
}

// callsMethod reports whether any method with one of the names is called in
// the file.
func (fc *fileCtx) callsMethod(names ...string) bool {
	found := false
	ast.Inspect(fc.file, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok {
			m := methodName(c)
			for _, want := range names {
				if m == want {
					found = true
				}
			}
		}
		return !found
	})
	return found
}

// assignsField reports whether the file assigns to x.<field> anywhere.
func (fc *fileCtx) assignsField(field string) bool {
	found := false
	ast.Inspect(fc.file, func(n ast.Node) bool {
		if as, ok := n.(*ast.AssignStmt); ok {
			for _, l := range as.Lhs {
				if sel, ok := l.(*ast.SelectorExpr); ok && sel.Sel.Name == field {
					found = true
				}
			}
		}
		return !found
	})
	return found
}
