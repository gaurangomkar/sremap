import requests

FRAUD_URL = "https://fraud-check.internal/api/score"


def score(customer_id, total):
    # Blocking call with no timeout. If fraud-check hangs, so does the worker.
    r = requests.post(FRAUD_URL, json={"customer": customer_id, "total": total})
    return r.json().get("score", 0)
