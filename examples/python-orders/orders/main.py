import structlog
import sentry_sdk
from fastapi import FastAPI, HTTPException
from prometheus_client import make_asgi_app
from pydantic import BaseModel

from . import cache, db, events
from .clients import fraud, payments
from .config import SENTRY_DSN
from .metrics import ORDERS_CREATED, PAYMENT_LATENCY

log = structlog.get_logger()

if SENTRY_DSN:
    sentry_sdk.init(dsn=SENTRY_DSN, traces_sample_rate=0.1)

app = FastAPI(title="orders")
app.mount("/metrics", make_asgi_app())


class Order(BaseModel):
    customer_id: str
    total: int
    channel: str = "web"


@app.on_event("startup")
async def startup():
    await db.connect()


@app.get("/healthz")
async def healthz():
    return {"status": "ok"}


@app.get("/readyz")
async def readyz():
    await db.ping()
    return {"status": "ready"}


@app.post("/orders", status_code=201)
async def create_order(order: Order):
    if fraud.score(order.customer_id, order.total) > 80:
        raise HTTPException(status_code=422, detail="rejected")
    order_id = await db.insert_order(order)
    with PAYMENT_LATENCY.time():
        await payments.charge(order_id, order.total)
    await events.publish_created(order_id, order.total)
    ORDERS_CREATED.labels(channel=order.channel).inc()
    log.info("order created", order_id=order_id)
    return {"id": order_id}


@app.get("/orders/{order_id}")
async def get_order(order_id: int):
    cached = await cache.get_order(order_id)
    if cached:
        return cached
    raise HTTPException(status_code=404)
