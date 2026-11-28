package main

import (
	"log/slog"
	"net/http"
	"os"
	"time"
)

func main() {
	addr := os.Getenv("SVC_ADDR")
	http.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {})
	srv := &http.Server{Addr: addr, ReadHeaderTimeout: 5 * time.Second}
	slog.Info("starting", "addr", addr)
	_ = srv.ListenAndServe()
}
