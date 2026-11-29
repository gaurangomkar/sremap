package main

import (
	"database/sql"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"time"

	_ "github.com/lib/pq"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/redis/go-redis/v9"
)

var lookups = prometheus.NewCounterVec(prometheus.CounterOpts{
	Name: "catalog_lookups_total",
	Help: "Product lookups by cache result.",
}, []string{"cache"})

func main() {
	addr := flag.String("addr", ":8080", "address to listen on")
	flag.Parse()

	db, err := sql.Open("postgres", os.Getenv("DATABASE_URL"))
	if err != nil {
		slog.Error("open db", "err", err)
		os.Exit(1)
	}
	db.SetMaxOpenConns(20)
	db.SetConnMaxLifetime(30 * time.Minute)

	cache := redis.NewClient(&redis.Options{
		Addr:        "redis.catalog.internal:6379",
		DialTimeout: 2 * time.Second,
		ReadTimeout: 500 * time.Millisecond,
	})
	_ = cache

	prometheus.MustRegister(lookups)

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, r *http.Request) {
		if err := db.PingContext(r.Context()); err != nil {
			http.Error(w, "db", http.StatusServiceUnavailable)
		}
	})
	mux.Handle("/metrics", promhttp.Handler())
	mux.HandleFunc("/products/", productHandler)

	srv := &http.Server{Addr: *addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	slog.Info("listening", "addr", *addr)
	if err := srv.ListenAndServe(); err != nil {
		slog.Error("serve", "err", err)
	}
}

func productHandler(w http.ResponseWriter, r *http.Request) {
	lookups.WithLabelValues("miss").Inc()
	w.WriteHeader(http.StatusOK)
}
