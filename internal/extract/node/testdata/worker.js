const axios = require("axios");
const got = require("got");
const mysql = require("mysql2/promise");
const mongoose = require("mongoose");
const amqp = require("amqplib");
const { createLogger } = require("winston");
const bunyan = require("bunyan");

const client = axios.create({
  baseURL: "https://user:secret@api.example.com/v1",
  timeout: 1500,
});
axios.get("https://example.com/health");
got("https://example.com/jobs", { timeout: 3000 });
got.post("https://example.com/events");

const log = createLogger();
const bunyanLog = bunyan.createLogger({ name: "worker" });

async function processJob() {
  const db = await mysql.createConnection({ host: process.env["DB_HOST"] });
  await mongoose.connect(process.env.MONGO_URL);
  const conn = await amqp.connect("amqp://guest:guest@rabbit.example.com");
  return client.get("/jobs");
}

module.exports = { processJob };
