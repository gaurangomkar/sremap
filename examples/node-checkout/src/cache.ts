import Redis from 'ioredis';
import { config } from './config';

export const redis = new Redis({
  host: config.redisHost,
  port: 6379,
  maxRetriesPerRequest: 2,
  commandTimeout: 200,
});
