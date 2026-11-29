import argparse
import asyncio
import logging
import os
from os import environ

import boto3
import grpc
import redis
import requests as rq
from fastapi import FastAPI
from prometheus_client import Counter, Histogram, start_http_server
from requests.adapters import HTTPAdapter
from tenacity import retry, stop_after_attempt
from urllib3.util.retry import Retry

API = "https://payments.example.com"
ORDERS_TOTAL = "orders_total"

app = FastAPI()
log = logging.getLogger(__name__)

orders = Counter(ORDERS_TOTAL, "Orders placed.", ["status"])
latency = Histogram(
    "request_seconds",
    documentation="Request latency.",
    labelnames=("route",),
    namespace="shop",
    buckets=[0.1, 0.5, 1],
)

DB_URL = os.getenv("DATABASE_URL", "postgres://localhost/shop")
REGION = environ.get("AWS_REGION")
TOKEN = os.environ["PAYMENTS_TOKEN"]


@app.get("/healthz")
def health():
    return {"ok": True}


@app.post("/orders/{order_id}")
@retry(stop=stop_after_attempt(3))
def charge(order_id: str):
    r = rq.post(f"{API}/v1/charges", json={"id": order_id}, timeout=5)
    rq.get("https://inventory.internal/items")
    return r.json()


def clients():
    s = rq.Session()
    s.mount("https://", HTTPAdapter(max_retries=Retry(total=3, backoff_factor=0.5)))
    s.get("https://user:secret@ledger.example.com/v2", verify=False)
    cache = redis.Redis(host="cache", port=6379, socket_timeout=2)
    sqs = boto3.client("sqs")
    ch = grpc.insecure_channel("stock:50051")
    return cache, sqs, ch


async def slow():
    await asyncio.wait_for(clients(), timeout=3.5)


def cli():
    p = argparse.ArgumentParser()
    p.add_argument("--port", "-p", type=int, default=8080, help="Port to listen on")
    p.add_argument("--dry-run", action="store_true", help="Do nothing")
    return p.parse_args()


if __name__ == "__main__":
    start_http_server(9100)
    import uvicorn
    uvicorn.run(app, host="0.0.0.0", port=8000)
