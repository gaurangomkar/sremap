import express from "express";
import { Counter, Registry } from "prom-client";
import pino from "pino";
import { Pool } from "pg";
import { createClient } from "redis";
import { Kafka } from "kafkajs";
import { S3Client } from "@aws-sdk/client-s3";

const logger = pino();
const pool = new Pool();
const redis = createClient();
const kafka = new Kafka({ brokers: [process.env.KAFKA_BROKERS] });
const s3 = new S3Client({ region: process.env["AWS_REGION"] });

const requests = new Counter({
  name: "http_requests_total",
  help: "Total HTTP requests",
  labelNames: ["method", "route"],
});

const app = express();
app.get("/healthz", (_req, res) => res.json({ ok: true }));
app.get("/readyz", (_req, res) => res.json({ ready: true }));
app.post("/api/orders", async (req, res) => {
  const response = await fetch(`https://api.example.com/orders`, {
    signal: AbortSignal.timeout(2500),
  });
  res.json(await response.json());
});

app.listen(Number(process.env.PORT || "8080"));
