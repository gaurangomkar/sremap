package store

import (
	"database/sql"
	"log/slog"

	"github.com/aws/aws-sdk-go-v2/service/sqs"
	_ "github.com/lib/pq"
	"github.com/sony/gobreaker"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	_ "net/http/pprof"
)

var _ = sql.Open
var _ = slog.Info
var _ = sqs.NewFromConfig
var _ = gobreaker.NewCircuitBreaker
var _ = otelhttp.NewHandler
