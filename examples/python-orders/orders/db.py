import asyncpg

from .config import settings

pool = None


async def connect():
    global pool
    pool = await asyncpg.create_pool(
        settings.database_url,
        min_size=2,
        max_size=10,
        command_timeout=5,
    )


async def ping():
    async with pool.acquire() as conn:
        await conn.execute("SELECT 1")


async def insert_order(order):
    async with pool.acquire() as conn:
        return await conn.fetchval(
            "INSERT INTO orders (customer_id, total) VALUES ($1, $2) RETURNING id",
            order.customer_id,
            order.total,
        )
