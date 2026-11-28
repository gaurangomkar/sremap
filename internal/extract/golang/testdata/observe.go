package main

import (
	"expvar"
	"net/http"

	"github.com/gorilla/mux"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
)

const namespace = "shop"

var (
	requests = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: namespace,
		Subsystem: "http",
		Name:      "requests_total",
		Help:      "Number of HTTP requests.",
	}, []string{"code", "method"})

	latency = prometheus.NewHistogram(prometheus.HistogramOpts{
		Name:    "request_duration_seconds",
		Help:    "Request latency.",
		Buckets: prometheus.DefBuckets,
	})

	queueDesc = prometheus.NewDesc(prometheus.BuildFQName(namespace, "queue", "depth"), "Items waiting.", []string{"queue"}, nil)

	hits = expvar.NewInt("cache_hits")

	noop = prometheus.NewGauge(prometheus.GaugeOpts{})
)

func routes(r *mux.Router, s *grpc.Server, meter metric.Meter) {
	http.Handle("/metrics", promhttp.Handler())
	http.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {})
	http.HandleFunc("GET /readyz", func(w http.ResponseWriter, _ *http.Request) {})
	r.HandleFunc("/api/v1/orders", nil).Methods("POST")
	r.HandleFunc("/-/reload", nil)

	resp, _ := http.Get("http://example.com/not-a-route")
	_ = resp

	_, _ = meter.Int64Counter("orders.created", metric.WithDescription("Orders created."), metric.WithUnit("1"))
	_ = otel.Tracer("shop/orders")

	_ = health.NewServer()
	RegisterOrdersServer(s, nil)
}

func RegisterOrdersServer(s *grpc.Server, impl any) {}
