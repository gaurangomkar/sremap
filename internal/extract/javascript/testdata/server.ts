import express from 'express';
import axios from 'axios';
import { Pool } from 'pg';
import Redis from 'ioredis';
import { Kafka } from 'kafkajs';
import client from 'prom-client';
import { S3Client } from '@aws-sdk/client-s3';
import * as grpc from '@grpc/grpc-js';
import rateLimit from 'express-rate-limit';
import pRetry from 'p-retry';
import { cleanEnv, str, port } from 'envalid';

const { PORT = 3000, LOG_LEVEL } = process.env;
const BILLING = process.env.BILLING_URL ?? 'http://billing:8080';
const region = process.env['AWS_REGION'];

const env = cleanEnv(process.env, {
  DATABASE_HOST: str(),
  METRICS_PORT: port({ default: 9464 }),
});

const app = express();
app.use(rateLimit({ windowMs: 60000, max: 100 }));

const pool = new Pool({ host: 'db.internal', connectionString: 'postgres://u:pw@db/x', statement_timeout: 5000 });
const redis = new Redis({ host: 'cache', commandTimeout: 250 });
const kafka = new Kafka({ clientId: 'orders', brokers: ['kafka-1:9092', 'kafka-2:9092'], retry: { retries: 5 } });
const s3 = new S3Client({ region });
const stock = new StockClient('stock:50051', grpc.credentials.createInsecure());

const requests = new client.Counter({ name: 'http_requests_total', help: 'Requests.', labelNames: ['route', 'code'] });

const billing = axios.create({ baseURL: BILLING, timeout: 3000 });

app.get('/healthz', (_req, res) => res.send('ok'));
app.get('/metrics', async (_req, res) => res.end(await client.register.metrics()));

app.post('/orders', async (req, res) => {
  await axios.post('https://fraud.internal/score', req.body);
  const r = await fetch(`${BILLING}/v1/invoices`, { method: 'POST', signal: AbortSignal.timeout(2000) });
  await pRetry(() => billing.post('/charge'), { retries: 3 });
  requests.inc();
  res.json(await r.json());
});

process.env.NODE_TLS_REJECT_UNAUTHORIZED = '0';

app.listen(PORT, () => console.log('up'));
