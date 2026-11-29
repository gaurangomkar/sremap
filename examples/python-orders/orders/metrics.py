from prometheus_client import Counter, Histogram

ORDERS_CREATED = Counter(
    "orders_created_total",
    "Orders accepted by the API.",
    ["channel"],
)
PAYMENT_LATENCY = Histogram(
    "payment_request_seconds",
    "Time spent waiting on the payments service.",
    namespace="orders",
)
