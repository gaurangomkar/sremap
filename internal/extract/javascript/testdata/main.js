const fastify = require('fastify')({ logger: true, connectionTimeout: 10000 });
const { createClient } = require('redis');
const amqp = require('amqplib');
const { program } = require('commander');

program.option('-p, --port <number>', 'port to listen on', '8080');

const cache = createClient({ url: 'redis://:hunter2@redis:6379' });

fastify.route({ method: ['GET', 'HEAD'], url: '/readyz', handler: async () => 'ok' });
fastify.get('/api/items/:id', async () => ({}));

async function main() {
  const conn = await amqp.connect(process.env.AMQP_URL);
  await fastify.listen({ port: 3000, host: '0.0.0.0' });
}
main();
