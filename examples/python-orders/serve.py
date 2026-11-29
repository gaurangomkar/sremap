import argparse

import uvicorn

if __name__ == "__main__":
    p = argparse.ArgumentParser(description="Run the orders API.")
    p.add_argument("--port", type=int, default=8000, help="HTTP port")
    p.add_argument("--workers", type=int, default=2, help="uvicorn worker processes")
    args = p.parse_args()
    uvicorn.run("orders.main:app", host="0.0.0.0", port=args.port, workers=args.workers)
