import client from 'prom-client';

client.collectDefaultMetrics();

export const checkouts = new client.Counter({
  name: 'checkout_completed_total',
  help: 'Checkouts that reached payment.',
  labelNames: ['result'],
});

export const inventoryLatency = new client.Histogram({
  name: 'checkout_inventory_request_seconds',
  help: 'Latency of calls to the inventory service.',
  buckets: [0.05, 0.1, 0.25, 0.5, 1],
});

export const registry = client.register;
