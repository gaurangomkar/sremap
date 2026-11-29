import { Kafka } from 'kafkajs';
import { SQSClient, SendMessageCommand } from '@aws-sdk/client-sqs';
import { config } from './config';

const kafka = new Kafka({ clientId: 'checkout', brokers: config.kafkaBrokers });
export const producer = kafka.producer();

const sqs = new SQSClient({ region: process.env.AWS_REGION });

export async function orderPlaced(id: string) {
  await producer.send({ topic: 'checkout.order-placed', messages: [{ key: id, value: id }] });
  await sqs.send(new SendMessageCommand({ QueueUrl: config.queueUrl, MessageBody: id }));
}
