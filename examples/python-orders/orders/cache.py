import redis.asyncio as redis

from .config import settings

client = redis.Redis(host=settings.redis_host, port=6379, socket_timeout=0.5)


async def get_order(order_id):
    return await client.get(f"order:{order_id}")


async def put_order(order_id, body):
    await client.set(f"order:{order_id}", body, ex=settings.cache_ttl_seconds)
