import json

from aiokafka import AIOKafkaProducer

from .config import settings

TOPIC = "orders.created"

producer = AIOKafkaProducer(
    bootstrap_servers=settings.kafka_brokers,
    acks="all",
    request_timeout_ms=10000,
)


async def publish_created(order_id, total):
    await producer.send_and_wait(TOPIC, json.dumps({"id": order_id, "total": total}).encode())
