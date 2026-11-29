import httpx
from tenacity import retry, stop_after_attempt, wait_exponential

from ..config import settings

client = httpx.AsyncClient(base_url=settings.payments_url, timeout=httpx.Timeout(3.0, connect=1.0))


@retry(stop=stop_after_attempt(3), wait=wait_exponential(multiplier=0.2))
async def charge(order_id, amount_cents):
    r = await client.post("/v1/charges", json={"order_id": order_id, "amount": amount_cents})
    r.raise_for_status()
    return r.json()["id"]
