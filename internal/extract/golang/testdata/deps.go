package client

import (
	"context"
	"database/sql"
	"net"
	"net/http"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/sony/gobreaker"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

const billingURL = "https://billing.internal.example.com/v1/charge"

func calls(ctx context.Context, base string) {
	http.Get("https://status.example.com/health")
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, billingURL, nil)
	_ = req
	http.NewRequest("GET", base+"/users", nil)

	good := &http.Client{Timeout: 5 * time.Second}
	bad := &http.Client{}
	_, _ = good, bad
	_ = http.DefaultClient

	conn, _ := grpc.NewClient("inventory:9090", grpc.WithTransportCredentials(insecure.NewCredentials()))
	_ = conn

	db, _ := sql.Open("postgres", "postgres://app:hunter2@db/app")
	_ = db

	rdb := redis.NewClient(&redis.Options{Addr: "cache:6379", DialTimeout: 2 * time.Second, MaxRetries: 3})
	_ = rdb

	cctx, cancel := context.WithTimeout(ctx, 800*time.Millisecond)
	defer cancel()
	_ = cctx

	cb := gobreaker.NewCircuitBreaker(gobreaker.Settings{Name: "billing", Timeout: 30 * time.Second})
	_ = cb

	d := net.Dialer{Timeout: 3 * time.Second}
	_ = d

	srv := &http.Server{Addr: ":8080", Handler: nil}
	_ = srv
	http.ListenAndServe(":9090", nil)
}
