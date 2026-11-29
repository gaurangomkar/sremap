const amqp = require('amqplib');
const { program } = require('commander');

program
  .option('--prefetch <n>', 'messages to fetch at once', '10')
  .option('--queue <name>', 'queue to consume', 'emails');
program.parse();

async function run() {
  const conn = await amqp.connect(process.env.RABBITMQ_URL);
  const ch = await conn.createChannel();
  await ch.prefetch(Number(program.opts().prefetch));
  await ch.consume(program.opts().queue, (msg) => ch.ack(msg));
}

run();
