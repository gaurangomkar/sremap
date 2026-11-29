package javascript

import (
	"testing"

	"github.com/gaurangomkar/sremap/internal/extract/exttest"
)

func TestDetectors(t *testing.T) {
	exttest.Run(t, NewTypeScript(), "src/app.ts", []exttest.Case{
		// HTTP clients
		{Name: "fetch", Src: "await fetch('https://api.example.com/v1', { signal: AbortSignal.timeout(3000) });\n",
			Want: []string{"1 dependency/http https://api.example.com/v1", "1 resilience/timeout 3000"}},
		{Name: "axios create", Src: "import axios from 'axios';\nconst c = axios.create({ baseURL: 'http://users:8080', timeout: 2000 });\n",
			Want: []string{"2 dependency/http http://users:8080", "2 resilience/timeout 2000"}},
		{Name: "axios no timeout", Src: "import axios from 'axios';\nconst c = axios.create({ baseURL: 'http://users:8080' });\n", Gaps: []string{"http-client-no-timeout"}},
		// HTTP servers
		{Name: "express", Src: "import express from 'express';\nconst app = express();\napp.get('/healthz', (req, res) => res.send('ok'));\napp.listen(3000);\n",
			Want: []string{"3 endpoint/http /healthz", "4 listener/http 3000"}, Attrs: map[string]string{"endpoint/http /healthz|role": "health"}},
		{Name: "fastify", Src: "import Fastify from 'fastify';\nconst app = Fastify();\napp.post('/orders', async () => 1);\n", Want: []string{"3 endpoint/http /orders"}},
		// databases
		{Name: "pg pool", Src: "import { Pool } from 'pg';\nconst p = new Pool({ host: 'pg.internal', password: 'hunter2', connectionTimeoutMillis: 2000 });\n",
			Want: []string{"2 dependency/postgres pg.internal", "2 resilience/timeout 2000"}, Not: []string{"*hunter2*"}},
		{Name: "ioredis", Src: "import Redis from 'ioredis';\nconst r = new Redis({ host: 'cache', maxRetriesPerRequest: 3 });\n", Want: []string{"2 dependency/redis cache", "2 resilience/retry 3"}},
		{Name: "prisma", Src: "import { PrismaClient } from '@prisma/client';\nconst db = new PrismaClient();\n", Want: []string{"2 dependency/sql Prisma"}},
		// queues
		{Name: "kafkajs", Src: "import { Kafka } from 'kafkajs';\nconst k = new Kafka({ brokers: ['kafka:9092'] });\n", Want: []string{"2 dependency/kafka kafka:9092"}},
		{Name: "amqplib", Src: "import amqp from 'amqplib';\nconst c = await amqp.connect('amqp://rabbit');\n", Want: []string{"2 dependency/amqp amqp://rabbit"}},
		// gRPC
		{Name: "grpc-js", Src: "import * as grpc from '@grpc/grpc-js';\nconst c = new Client('payments:50051', grpc.credentials.createInsecure());\n", Want: []string{"2 dependency/grpc payments:50051"}, Gaps: []string{"plaintext-grpc@2"}},
		// metrics
		{Name: "prom-client", Src: "import client from 'prom-client';\nconst h = new client.Histogram({ name: 'http_seconds', help: 'Latency', labelNames: ['route'] });\n",
			Want: []string{"2 metric/prometheus http_seconds"}, Attrs: map[string]string{"metric/prometheus http_seconds|labels": "route"}},
		// env
		{Name: "process.env", Src: "const a = process.env.DB_URL;\nconst b = process.env['PORT'] ?? '3000';\n",
			Want: []string{"1 config/env DB_URL", "2 config/env PORT"}, Attrs: map[string]string{"config/env PORT|default": "3000"}},
		// retries
		{Name: "p-retry", Src: "import pRetry from 'p-retry';\nawait pRetry(run, { retries: 5 });\n", Want: []string{"2 resilience/retry 5"}},
	})
}

func TestNegatives(t *testing.T) {
	exttest.Run(t, NewTypeScript(), "src/app.ts", []exttest.Case{
		{Name: "line comments", None: true, Src: "// app.get('/x', h)\n// process.env.SECRET\n// fetch('https://x.example.com')\n"},
		{Name: "block comment", None: true, Src: "/**\n * new Pool({ host: 'pg' })\n * app.listen(3000)\n */\n"},
		{Name: "strings", None: true, Src: "const s = \"app.get('/x', h) process.env.A\";\nconst t = `fetch('https://x.example.com')`;\n"},
		{Name: "client post is not a route", Src: "import express from 'express';\nclient.post('/orders', body);\n", Not: []string{"endpoint/*"}},
		{Name: "map get", Src: "const m = new Map();\nm.get('/healthz');\n", Not: []string{"endpoint/*"}},
	})
	exttest.Run(t, NewJavaScript(), "src/app.js", []exttest.Case{
		{Name: "js comments", None: true, Src: "// require('pg')\n/* new Redis({ host: 'x' }) */\n"},
	})
}
