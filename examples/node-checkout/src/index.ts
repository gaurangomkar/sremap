import express from 'express';
import pino from 'pino';
import { config } from './config';
import { ping } from './db';
import { producer } from './events';
import { registry } from './metrics';
import { checkout } from './routes/checkout';

const log = pino();
const app = express();
app.use(express.json());

app.get('/livez', (_req, res) => res.send('ok'));
app.get('/readyz', async (_req, res) => {
  await ping();
  res.send('ready');
});
app.get('/metrics', async (_req, res) => {
  res.set('Content-Type', registry.contentType);
  res.end(await registry.metrics());
});
app.use('/api', checkout);

async function main() {
  await producer.connect();
  const server = app.listen(config.port, () => log.info({ port: config.port }, 'listening'));
  server.keepAliveTimeout = 65000;
}

main();
