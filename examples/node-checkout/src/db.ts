import { Pool } from 'pg';
import { config } from './config';

export const pool = new Pool({
  host: config.databaseHost,
  max: 20,
  idleTimeoutMillis: 30000,
  connectionTimeoutMillis: 2000,
});

export async function ping(): Promise<void> {
  await pool.query('SELECT 1');
}
