import 'dotenv/config';

export const config = {
  port: Number(process.env.PORT ?? 8080),
  databaseHost: process.env.PGHOST ?? 'localhost',
  redisHost: process.env.REDIS_HOST ?? 'localhost',
  kafkaBrokers: (process.env.KAFKA_BROKERS ?? 'localhost:9092').split(','),
  inventoryUrl: process.env.INVENTORY_URL ?? 'http://inventory:8080',
  queueUrl: process.env.ORDER_QUEUE_URL,
};
