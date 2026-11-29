package javascript

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/gaurangomkar/sremap/internal/extract"
	"github.com/gaurangomkar/sremap/internal/extract/syntax"
)

func extractor(p string) *syntax.Extractor {
	if strings.HasSuffix(p, ".js") {
		return NewJavaScript()
	}
	return NewTypeScript()
}

func run(t *testing.T, path string, src []byte) (extract.Result, map[string]map[string]string) {
	t.Helper()
	if src == nil {
		var err error
		if src, err = os.ReadFile(path); err != nil {
			t.Fatal(err)
		}
	}
	res, err := extractor(path).Extract(context.Background(), extract.File{Path: path, Src: src})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]map[string]string{}
	for _, f := range res.Facts {
		a := map[string]string{"detail": f.Detail, "conf": string(f.Confidence)}
		for k, v := range f.Attrs {
			a[k] = v
		}
		got[fmt.Sprintf("%d %s/%s %s", f.Location.Line, f.Kind, f.Category, f.Name)] = a
	}
	return res, got
}

func expect(t *testing.T, got map[string]map[string]string, want ...string) {
	t.Helper()
	for _, w := range want {
		if _, ok := got[w]; !ok {
			t.Errorf("missing %q", w)
		}
	}
}

func gaps(res extract.Result) map[string]int {
	m := map[string]int{}
	for _, g := range res.Gaps {
		m[fmt.Sprintf("%s@%d", g.Rule, g.Location.Line)]++
	}
	return m
}

func TestExpressServer(t *testing.T) {
	res, got := run(t, "testdata/server.ts", nil)
	expect(t, got,
		"13 config/env PORT",
		"13 config/env LOG_LEVEL",
		"14 config/env BILLING_URL",
		"15 config/env AWS_REGION",
		"18 config/env DATABASE_HOST",
		"19 config/env METRICS_PORT",
		"22 entrypoint/app testdata/server.ts",
		"23 resilience/rate-limit 100",
		"25 dependency/postgres db.internal",
		"25 resilience/timeout 5000",
		"26 dependency/redis cache",
		"27 dependency/kafka kafka-1:9092,kafka-2:9092",
		"27 resilience/retry 5",
		"28 dependency/aws AWS SDK: s3",
		"29 dependency/grpc stock:50051",
		"31 metric/prometheus http_requests_total",
		"33 dependency/http {BILLING}",
		"33 resilience/timeout 3000",
		"35 endpoint/http /healthz",
		"36 endpoint/http /metrics",
		"38 endpoint/http /orders",
		"39 dependency/http https://fraud.internal/score",
		"40 dependency/http {BILLING}/v1/invoices",
		"40 resilience/timeout 2000",
		"41 resilience/retry 3",
		"48 listener/http {PORT}",
	)
	if got["13 config/env PORT"]["default"] != "3000" {
		t.Errorf("PORT default = %q", got["13 config/env PORT"]["default"])
	}
	if got["19 config/env METRICS_PORT"]["default"] != "9464" {
		t.Errorf("METRICS_PORT default = %q", got["19 config/env METRICS_PORT"]["default"])
	}
	if m := got["31 metric/prometheus http_requests_total"]; m["labels"] != "route,code" || m["type"] != "counter" {
		t.Errorf("metric = %v", m)
	}
	if got["36 endpoint/http /metrics"]["role"] != "metrics" || got["35 endpoint/http /healthz"]["role"] != "health" {
		t.Error("route roles wrong")
	}
	for k := range got {
		if strings.Contains(k, "/charge") {
			t.Errorf("client call taken for a route: %s", k)
		}
		if strings.Contains(k, "pw@") || strings.Contains(k, "postgres://") {
			t.Errorf("connection string leaked: %s", k)
		}
	}
	want := map[string]int{
		"plaintext-grpc@29":         1,
		"http-client-no-timeout@39": 1,
		"tls-verify-disabled@46":    1,
	}
	g := gaps(res)
	for k := range want {
		if g[k] == 0 {
			t.Errorf("missing gap %s", k)
		}
	}
	if g["http-client-no-timeout@40"] > 0 {
		t.Error("fetch with AbortSignal.timeout reported as missing a timeout")
	}
}

func TestNestController(t *testing.T) {
	_, got := run(t, "testdata/orders.controller.ts", nil)
	expect(t, got,
		"9 endpoint/http /orders",
		"11 config/config-key ORDERS_PAGE_SIZE",
		"14 endpoint/http /orders/:id",
		"17 endpoint/http /orders",
		"23 endpoint/http /health",
	)
	if got["23 endpoint/http /health"]["role"] != "health" {
		t.Error("health role")
	}
	if got["17 endpoint/http /orders"]["method"] != "POST" {
		t.Error("POST method")
	}
}

func TestFastifyJS(t *testing.T) {
	_, got := run(t, "testdata/main.js", nil)
	expect(t, got,
		"1 entrypoint/app testdata/main.js",
		"6 config/flag port",
		"8 dependency/redis redis://REDACTED@redis:6379",
		"10 endpoint/http /readyz",
		"11 endpoint/http /api/items/:id",
		"14 dependency/amqp {process.env.AMQP_URL}",
		"14 config/env AMQP_URL",
		"15 listener/http 3000",
	)
	if m := got["10 endpoint/http /readyz"]; m["method"] != "GET,HEAD" || m["role"] != "readiness" {
		t.Errorf("readyz = %v", m)
	}
	if got["6 config/flag port"]["default"] != "8080" {
		t.Error("flag default")
	}
}

func TestNextRoutes(t *testing.T) {
	_, got := run(t, "testdata/app/api/orders/[id]/route.ts", nil)
	expect(t, got, "1 endpoint/http /api/orders/[id]", "4 endpoint/http /api/orders/[id]")
	_, got = run(t, "pages/api/health.ts", []byte("export default function handler(req, res) { res.end('ok') }\n"))
	expect(t, got, "1 endpoint/http /api/health")
	_, got = run(t, "app/(shop)/cart/route.ts", []byte("export function POST() {}\n"))
	expect(t, got, "1 endpoint/http /cart")
}

func TestSnippets(t *testing.T) {
	cases := []struct{ name, path, src, want string }{
		{"require destructure", "a.js", "const { Pool } = require('pg');\nconst p = new Pool({ host: 'pg' });\n", "2 dependency/postgres pg"},
		{"import alias", "a.ts", "import { Counter as C } from 'prom-client';\nnew C({ name: 'jobs_total', help: 'x' });\n", "2 metric/prometheus jobs_total"},
		{"otel", "a.ts", "import { metrics } from '@opentelemetry/api';\nconst m = metrics.getMeter('x');\nm.createHistogram('job.duration', { unit: 's' });\n", "3 metric/otel job.duration"},
		{"router", "a.ts", "import { Router } from 'express';\nconst r = Router();\nr.delete('/items/:id', auth, remove);\n", "3 endpoint/http /items/:id"},
		{"hono", "a.ts", "import { Hono } from 'hono';\nconst app = new Hono();\napp.get('/livez', (c) => c.text('ok'));\n", "3 endpoint/http /livez"},
		{"import.meta.env", "a.ts", "const u = import.meta.env.VITE_API_URL;\n", "1 config/env VITE_API_URL"},
		{"mongoose", "a.ts", "import mongoose from 'mongoose';\nawait mongoose.connect(process.env.MONGO_URI!);\n", "2 dependency/mongodb Mongoose"},
		{"aws v2", "a.js", "const AWS = require('aws-sdk');\nconst q = new AWS.SQS();\n", "2 dependency/aws AWS SDK: sqs"},
		{"opossum", "a.ts", "import CircuitBreaker from 'opossum';\nconst b = new CircuitBreaker(call, { timeout: 3000, errorThresholdPercentage: 50 });\n", "2 resilience/circuit-breaker 50"},
		{"rejectUnauthorized", "a.ts", "import https from 'https';\nconst agent = new https.Agent({ rejectUnauthorized: false });\n", ""},
		{"bullmq", "a.ts", "import { Queue } from 'bullmq';\nconst q = new Queue('emails', { connection });\n", "2 dependency/redis BullMQ queue emails"},
		{"axios retry", "a.ts", "import axiosRetry from 'axios-retry';\naxiosRetry(client, { retries: 4 });\n", "2 resilience/retry 4"},
		{"nest listen", "a.ts", "import { NestFactory } from '@nestjs/core';\nconst app = await NestFactory.create(AppModule);\nawait app.listen(process.env.PORT ?? 3000);\n", "2 entrypoint/app a.ts"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res, got := run(t, c.path, []byte(c.src))
			if c.want == "" {
				if len(res.Gaps) != 1 || res.Gaps[0].Rule != "tls-verify-disabled" {
					t.Errorf("gaps = %+v", res.Gaps)
				}
				return
			}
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
	ts, js := NewTypeScript(), NewJavaScript()
	for p, want := range map[string]bool{
		"src/server.ts":      true,
		"src/App.tsx":        true,
		"src/server.test.ts": false,
		"src/server.spec.ts": false,
		"src/__tests__/x.ts": false,
		"src/types.d.ts":     false,
		"e2e/login.ts":       false,
		"src/x.stories.tsx":  false,
	} {
		if got := ts.Match(p, false); got != want {
			t.Errorf("TS Match(%q) = %v, want %v", p, got, want)
		}
	}
	for p, want := range map[string]bool{
		"index.js":             true,
		"lib/a.mjs":            true,
		"lib/a.cjs":            true,
		"public/vendor.min.js": false,
		"build/main.js":        false,
		"src/a.ts":             false,
	} {
		if got := js.Match(p, false); got != want {
			t.Errorf("JS Match(%q) = %v, want %v", p, got, want)
		}
	}
}
