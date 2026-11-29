package python

import (
	"testing"

	"github.com/gaurangomkar/sremap/internal/extract/exttest"
)

// One case per detector family, so a regression names what broke.
func TestDetectors(t *testing.T) {
	exttest.Run(t, New(), "svc/app.py", []exttest.Case{
		// HTTP clients
		{Name: "requests", Src: "import requests\nrequests.get('https://api.example.com/v1', timeout=3)\n",
			Want: []string{"2 dependency/http https://api.example.com/v1", "2 resilience/timeout 3"}},
		{Name: "requests no timeout", Src: "import requests\nrequests.post('https://hooks.example.com/x', json={})\n", Gaps: []string{"http-client-no-timeout@2"}},
		{Name: "aiohttp session", Src: "import aiohttp\ns = aiohttp.ClientSession(base_url='http://users:8080', timeout=aiohttp.ClientTimeout(total=5))\n",
			Want: []string{"2 dependency/http http://users:8080"}},
		// HTTP servers
		{Name: "fastapi", Src: "from fastapi import FastAPI\napp = FastAPI()\n@app.get('/healthz')\ndef h(): pass\n@app.post('/orders')\ndef o(): pass\n",
			Want: []string{"3 endpoint/http /healthz", "5 endpoint/http /orders"}, Attrs: map[string]string{"endpoint/http /healthz|role": "health"}},
		{Name: "fastapi router prefix", Src: "from fastapi import APIRouter\nr = APIRouter(prefix='/api')\n@r.get('/items')\ndef i(): pass\n", Want: []string{"3 endpoint/http /api/items"}},
		{Name: "uvicorn", Src: "import uvicorn\nuvicorn.run(app, host='0.0.0.0', port=8000)\n", Want: []string{"2 listener/http 8000"}},
		// databases and caches
		{Name: "sqlalchemy", Src: "from sqlalchemy import create_engine\ne = create_engine('postgresql://u:pw@db:5432/app')\n", Want: []string{"2 dependency/sql SQLAlchemy engine"}, Not: []string{"*pw@*"}},
		{Name: "psycopg", Src: "import psycopg2\nc = psycopg2.connect(host='pg.internal', password='hunter2')\n", Want: []string{"2 dependency/postgres pg.internal"}, Not: []string{"*hunter2*"}},
		{Name: "redis", Src: "import redis\nr = redis.Redis(host='cache', port=6379, socket_timeout=2)\n", Want: []string{"2 dependency/redis cache", "2 resilience/timeout 2"}},
		{Name: "pymongo", Src: "from pymongo import MongoClient\nm = MongoClient('mongodb://mongo:27017')\n", Want: []string{"2 dependency/mongodb MongoDB"}},
		// queues
		{Name: "pika", Src: "import pika\nc = pika.BlockingConnection(pika.ConnectionParameters(host='rabbit'))\n", Want: []string{"2 dependency/amqp RabbitMQ"}},
		{Name: "boto3 sqs", Src: "import boto3\nq = boto3.client('sqs')\n", Want: []string{"2 dependency/aws AWS SDK (boto3): sqs"}},
		// gRPC
		{Name: "grpc channel", Src: "import grpc\nch = grpc.insecure_channel('payments:50051')\n", Want: []string{"2 dependency/grpc payments:50051"}},
		// metrics
		{Name: "prometheus", Src: "from prometheus_client import Counter, start_http_server\nC = Counter('orders_total', 'Orders', ['status'])\nstart_http_server(9100)\n",
			Want: []string{"2 metric/prometheus orders_total"}, Attrs: map[string]string{"metric/prometheus orders_total|labels": "status"}},
		// env and config
		{Name: "os.environ", Src: "import os\na = os.environ['DB_URL']\nb = os.environ.get('LOG_LEVEL', 'info')\nc = os.getenv('PORT', '8080')\n",
			Want: []string{"2 config/env DB_URL", "3 config/env LOG_LEVEL", "4 config/env PORT"}, Attrs: map[string]string{"config/env PORT|default": "8080"}},
		{Name: "argparse", Src: "import argparse\np = argparse.ArgumentParser()\np.add_argument('--workers', type=int, default=4, help='Worker count')\n", Want: []string{"3 config/flag workers"}},
		// retries
		{Name: "tenacity", Src: "from tenacity import retry, stop_after_attempt\n@retry(stop=stop_after_attempt(5))\ndef f(): pass\n", Want: []string{"2 resilience/retry stop_after_attempt(5)"}},
		{Name: "urllib3 retry", Src: "from urllib3.util import Retry\nr = Retry(total=3, backoff_factor=0.5)\n", Want: []string{"2 resilience/retry 3"}},
		// TLS
		{Name: "verify false", Src: "import requests\nrequests.get('https://x.example.com', verify=False, timeout=1)\n", Gaps: []string{"tls-verify-disabled@2"}},
	})
}

func TestNegatives(t *testing.T) {
	exttest.Run(t, New(), "svc/app.py", []exttest.Case{
		{Name: "comments", None: true, Src: "# requests.get('https://x.example.com')\n# os.environ['SECRET']\n"},
		{Name: "docstring", None: true, Src: "def f():\n    \"\"\"Calls requests.get('https://x.example.com') and redis.Redis(host='x').\"\"\"\n"},
		{Name: "strings", None: true, Src: "s = \"@app.get('/x') os.getenv('A') grpc.insecure_channel('h:1')\"\n"},
		{Name: "dict get", Src: "d = {}\nd.get('/x')\ncache.get('https://not-a-call-target')\n", Not: []string{"endpoint/*"}},
		{Name: "user retry decorator", Src: "def retry(f): return f\n@retry\ndef g(): pass\n", Not: []string{"resilience/*"}},
	})
}
