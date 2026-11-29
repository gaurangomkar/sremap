import axios from 'axios';
import CircuitBreaker from 'opossum';
import { config } from '../config';

const http = axios.create({ baseURL: config.inventoryUrl, timeout: 1500 });

async function reserve(sku: string, qty: number) {
  const { data } = await http.post('/v1/reservations', { sku, qty });
  return data;
}

export const reserveStock = new CircuitBreaker(reserve, {
  timeout: 2000,
  errorThresholdPercentage: 50,
  resetTimeout: 10000,
});
