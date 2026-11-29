package python

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/gaurangomkar/sremap/internal/extract"
	"github.com/gaurangomkar/sremap/internal/inventory"
)

func extractFile(t *testing.T, path string) extract.Result {
	t.Helper()
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	res, err := New().Extract(context.Background(), extract.File{Path: path, Package: "testdata", Src: src})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func index(res extract.Result) map[string]inventory.Fact {
	m := map[string]inventory.Fact{}
	for _, f := range res.Facts {
		m[fmt.Sprintf("%d %s/%s %s", f.Location.Line, f.Kind, f.Category, f.Name)] = f
	}
	return m
}

func TestApp(t *testing.T) {
	res := extractFile(t, "testdata/app.py")
	got := index(res)
	want := []string{
		"20 entrypoint/app testdata/app.py",
		"71 entrypoint/main testdata/app.py",
		"23 metric/prometheus orders_total",
		"24 metric/prometheus shop_request_seconds",
		"32 config/env DATABASE_URL",
		"33 config/env AWS_REGION",
		"34 config/env PAYMENTS_TOKEN",
		"37 endpoint/http /healthz",
		"42 endpoint/http /orders/{order_id}",
		"43 resilience/retry stop_after_attempt(3)",
		"45 dependency/http {API}/v1/charges",
		"45 resilience/timeout 5",
		"46 dependency/http https://inventory.internal/items",
		"52 resilience/retry 3",
		"53 dependency/http https://REDACTED@ledger.example.com/v2",
		"54 dependency/redis cache",
		"54 resilience/timeout 2",
		"55 dependency/aws AWS SDK (boto3): sqs",
		"56 dependency/grpc stock:50051",
		"61 resilience/timeout 3.5",
		"66 config/flag port",
		"67 config/flag dry-run",
		"72 endpoint/metrics /metrics",
		"72 listener/http 9100",
		"74 listener/http 8000",
		"3 telemetry/logging logging (stdlib)",
		"12 telemetry/metrics-lib prometheus_client",
	}
	for _, w := range want {
		if _, ok := got[w]; !ok {
			t.Errorf("missing %q", w)
		}
	}
	if f := got["37 endpoint/http /healthz"]; f.Attrs["role"] != "health" || f.Attrs["method"] != "GET" {
		t.Errorf("healthz attrs = %v", f.Attrs)
	}
	if f := got["32 config/env DATABASE_URL"]; f.Attrs["default"] != "postgres://localhost/shop" {
		t.Errorf("default = %q", f.Attrs["default"])
	}
	if f := got["66 config/flag port"]; f.Attrs["default"] != "8080" || f.Detail != "Port to listen on" {
		t.Errorf("flag = %+v", f)
	}
	if f := got["23 metric/prometheus orders_total"]; f.Attrs["type"] != "counter" || f.Attrs["labels"] != "status" {
		t.Errorf("metric attrs = %v", f.Attrs)
	}
	for _, k := range []string{"10 dependency/http requests", "14 resilience/retry tenacity"} {
		if _, ok := got[k]; ok {
			t.Errorf("%q should be dropped, the call sites say more", k)
		}
	}
	for _, f := range res.Facts {
		if f.Kind == inventory.KindDependency && f.Category == "postgres" {
			t.Errorf("env default should not become a dependency: %+v", f)
		}
	}

	gaps := map[string]int{}
	for _, g := range res.Gaps {
		gaps[g.Rule] = g.Location.Line
	}
	for rule, line := range map[string]int{"http-client-no-timeout": 46, "plaintext-grpc": 56, "tls-verify-disabled": 53} {
		if gaps[rule] != line {
			t.Errorf("gap %s at line %d, want %d", rule, gaps[rule], line)
		}
	}
	if len(res.Gaps) != 3 {
		t.Errorf("got %d gaps, want 3: %+v", len(res.Gaps), res.Gaps)
	}
}

func TestSettings(t *testing.T) {
	res := extractFile(t, "testdata/settings.py")
	got := index(res)
	for _, w := range []string{"8 config/env SHOP_DATABASE_URL", "9 config/env SHOP_CACHE_TTL"} {
		if _, ok := got[w]; !ok {
			t.Errorf("missing %q", w)
		}
	}
	if len(res.Gaps) != 1 || res.Gaps[0].Rule != "debug-mode-enabled" || res.Gaps[0].Location.Line != 3 {
		t.Errorf("gaps = %+v", res.Gaps)
	}
}

func TestSnippets(t *testing.T) {
	cases := []struct {
		name, src, want string
	}{
		{"flask route", "from flask import Flask\napp = Flask(__name__)\n@app.route('/readyz', methods=['GET', 'HEAD'])\ndef r(): pass\n", "3 endpoint/http /readyz"},
		{"django path", "from django.urls import path\nurlpatterns = [path('api/orders/', v)]\n", "2 endpoint/http /api/orders/"},
		{"httpx client", "import httpx\nc = httpx.AsyncClient(base_url='http://users:8080', timeout=2)\n", "2 dependency/http http://users:8080"},
		{"kafka", "from kafka import KafkaProducer\np = KafkaProducer(bootstrap_servers='kafka:9092')\n", "2 dependency/kafka kafka:9092"},
		{"confluent", "from confluent_kafka import Producer\np = Producer({'bootstrap.servers': 'k:9092'})\n", "2 dependency/kafka k:9092"},
		{"click", "import click\n@click.option('--workers', default=4, envvar='WORKERS')\ndef m(w): pass\n", "2 config/env WORKERS"},
		{"otel", "from opentelemetry import metrics\nm = metrics.get_meter('x')\nc = m.create_counter('jobs.done', unit='1')\n", "3 metric/otel jobs.done"},
		{"celery", "from celery import Celery\napp = Celery('w', broker='amqp://guest:pw@mq//')\n", "2 dependency/queue amqp://REDACTED@mq//"},
		{"breaker", "import pybreaker\nb = pybreaker.CircuitBreaker(fail_max=5)\n", "2 resilience/circuit-breaker 5"},
		{"aiohttp route", "from aiohttp import web\napp = web.Application()\napp.router.add_get('/health', h)\n", "3 endpoint/http /health"},
		{"grpc server", "import grpc\ns = grpc.server(None)\ns.add_insecure_port('[::]:50051')\n", "3 listener/grpc [::]:50051"},
		{"decouple", "from decouple import config\nX = config('SECRET_KEY', default='x')\n", "2 config/env SECRET_KEY"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res, err := New().Extract(context.Background(), extract.File{Path: "x.py", Src: []byte(c.src)})
			if err != nil {
				t.Fatal(err)
			}
			got := index(res)
			if _, ok := got[c.want]; !ok {
				t.Errorf("missing %q, got:", c.want)
				for k := range got {
					t.Log(k)
				}
			}
		})
	}
}

func TestMatch(t *testing.T) {
	e := New()
	for path, want := range map[string]bool{
		"svc/app.py":            true,
		"svc/test_app.py":       false,
		"svc/app_test.py":       false,
		"tests/helpers.py":      false,
		"svc/conftest.py":       false,
		"api/orders_pb2.py":     false,
		"app/migrations/001.py": false,
		"svc/app.pyc":           false,
	} {
		if got := e.Match(path, false); got != want {
			t.Errorf("Match(%q) = %v, want %v", path, got, want)
		}
	}
}
