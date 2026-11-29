package golang

import (
	"testing"

	"github.com/gaurangomkar/sremap/internal/extract/exttest"
)

func TestDetectors(t *testing.T) {
	exttest.Run(t, New(), "svc/main.go", []exttest.Case{
		{Name: "http client timeout", Src: "package main\nimport (\"net/http\"; \"time\")\nvar c = &http.Client{Timeout: 5 * time.Second}\n",
			Want: []string{"3 resilience/timeout 5 * time.Second"}},
		{Name: "http get literal", Src: "package main\nimport \"net/http\"\nfunc f() { http.Get(\"https://status.example.com/ping\") }\n",
			Want: []string{"3 dependency/http https://status.example.com/ping"}},
		{Name: "listen and serve", Src: "package main\nimport \"net/http\"\nfunc main() { http.ListenAndServe(\":8080\", nil) }\n",
			Want: []string{"3 listener/http :8080"}},
		{Name: "handle func health", Src: "package main\nimport \"net/http\"\nfunc main() { http.HandleFunc(\"/healthz\", h) }\n",
			Want: []string{"3 endpoint/http /healthz"}, Attrs: map[string]string{"endpoint/http /healthz|role": "health"}},
		{Name: "sql open", Src: "package main\nimport \"database/sql\"\nfunc f() { sql.Open(\"postgres\", \"postgres://u:hunter2@db/app\") }\n",
			Want: []string{"3 dependency/postgres postgres"}, Not: []string{"*hunter2*"}},
		{Name: "redis", Src: "package main\nimport \"github.com/redis/go-redis/v9\"\nvar r = redis.NewClient(&redis.Options{Addr: \"cache:6379\", MaxRetries: 3})\n",
			Want: []string{"dependency/redis cache:6379"}},
		{Name: "grpc dial", Src: "package main\nimport \"google.golang.org/grpc\"\nfunc f() { grpc.Dial(\"inventory:9090\") }\n", Want: []string{"dependency/grpc inventory:9090"}},
		{Name: "prometheus counter", Src: "package main\nimport \"github.com/prometheus/client_golang/prometheus\"\nvar c = prometheus.NewCounterVec(prometheus.CounterOpts{Name: \"jobs_total\", Help: \"Jobs\"}, []string{\"queue\"})\n",
			Want: []string{"metric/prometheus jobs_total"}},
		{Name: "getenv", Src: "package main\nimport \"os\"\nvar p = os.Getenv(\"PORT\")\n", Want: []string{"3 config/env PORT"}},
		{Name: "flag", Src: "package main\nimport \"flag\"\nvar w = flag.Int(\"workers\", 4, \"worker count\")\n", Want: []string{"3 config/flag workers"}},
		{Name: "insecure tls", Src: "package main\nimport \"crypto/tls\"\nvar c = &tls.Config{InsecureSkipVerify: true}\n", Gaps: []string{"tls-verify-disabled"}},
	})
}

func TestNegatives(t *testing.T) {
	exttest.Run(t, New(), "svc/main.go", []exttest.Case{
		{Name: "comments", Src: "package main\n// http.Get(\"https://x.example.com\")\n/* os.Getenv(\"SECRET\") */\n", Not: []string{"dependency/*", "config/*", "endpoint/*"}},
		{Name: "strings", Src: "package main\nvar s = `http.ListenAndServe(\":8080\", nil) os.Getenv(\"A\")`\n", Not: []string{"listener/*", "config/*"}},
		{Name: "map lookup", Src: "package main\nvar m = map[string]int{}\nfunc f() { _ = m[\"/healthz\"] }\n", Not: []string{"endpoint/*"}},
	})
}
