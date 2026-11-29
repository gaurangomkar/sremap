import { Router } from 'express';
import { pool } from '../db';
import { redis } from '../cache';
import { orderPlaced } from '../events';
import { checkouts, inventoryLatency } from '../metrics';
import { reserveStock } from '../clients/inventory';
import { quote } from '../clients/tax';

export const checkout = Router();

checkout.post('/checkout', async (req, res) => {
  const end = inventoryLatency.startTimer();
  await reserveStock.fire(req.body.sku, req.body.qty);
  end();
  const tax = await quote(req.body.total, req.body.country);
  const { rows } = await pool.query('INSERT INTO orders (total, tax) VALUES ($1, $2) RETURNING id', [req.body.total, tax]);
  await redis.del(`cart:${req.body.cartId}`);
  await orderPlaced(rows[0].id);
  checkouts.inc({ result: 'ok' });
  res.status(201).json({ id: rows[0].id });
});

checkout.get('/checkout/:id', async (req, res) => {
  const { rows } = await pool.query('SELECT * FROM orders WHERE id = $1', [req.params.id]);
  res.json(rows[0] ?? null);
});
