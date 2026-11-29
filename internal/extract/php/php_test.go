package php

import (
	"os"
	"testing"

	"github.com/gaurangomkar/sremap/internal/extract/exttest"
)

func file(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestFixtures(t *testing.T) {
	exttest.Run(t, New(), "", []exttest.Case{{
		Name: "laravel routes",
		Path: "routes/api.php",
		Src:  file(t, "testdata/api.php"),
		Want: []string{
			"6 endpoint/http /healthz",
			"8 resilience/rate-limit throttle:60,1",
			"9 endpoint/http /api/orders/{id}",
			"10 endpoint/http /api/orders",
			"12 endpoint/http /api/v2/refunds",
		},
		Attrs: map[string]string{"endpoint/http /healthz|role": "health", "endpoint/http /api/orders|method": "POST"},
	}, {
		Name: "service",
		Path: "app/Services/PaymentService.php",
		Src:  file(t, "testdata/PaymentService.php"),
		Want: []string{
			"17 dependency/http https://ledger.example.com",
			"17 resilience/timeout 4",
			"17 resilience/timeout 1",
			"18 metric/prometheus payments_charges_total",
			"19 dependency/postgres pg.internal",
			"19 config/env DB_USER",
			"19 config/env DB_PASSWORD",
			"24 dependency/http https://fx.example.com/latest?from={from}",
			"24 resilience/timeout 3",
			"24 resilience/retry 2",
			"29 dependency/http https://hooks.example.com/payments",
			"31 resilience/timeout 5",
			"32 config/env AWS_REGION",
			"33 config/env LOG_LEVEL",
		},
		Attrs: map[string]string{
			"metric/prometheus payments_charges_total|labels": "result",
			"config/env AWS_REGION|default":                   "eu-west-1",
			"config/env LOG_LEVEL|default":                    "info",
		},
		Gaps: []string{"tls-verify-disabled@30"},
	}})
}

func TestDetectors(t *testing.T) {
	exttest.Run(t, New(), "src/X.php", []exttest.Case{
		{Name: "symfony attributes", Src: "<?php\nuse Symfony\\Component\\Routing\\Attribute\\Route;\n#[Route('/api/orders')]\nclass OrderController {\n  #[Route('/{id}', methods: ['GET', 'HEAD'])]\n  public function show() {}\n  #[Route('', methods: ['POST'])]\n  public function create() {}\n}",
			Want:  []string{"5 endpoint/http /api/orders/{id}", "7 endpoint/http /api/orders"},
			Attrs: map[string]string{"endpoint/http /api/orders/{id}|method": "GET,HEAD", "endpoint/http /api/orders|method": "POST"}},
		{Name: "slim", Src: "<?php\nuse Slim\\Factory\\AppFactory;\n$app = AppFactory::create();\n$app->group('/v1', function ($g) {\n  $g->get('/ping', function ($req, $res) { return $res; });\n});\n$app->get('/metrics', MetricsAction::class);",
			Want: []string{"endpoint/http /v1/ping", "endpoint/http /metrics", "entrypoint/app src/X.php"}},
		{Name: "guzzle client get", Src: "<?php\n$client->get('https://status.example.com/ping', ['timeout' => 2]);",
			Want: []string{"dependency/http https://status.example.com/ping", "resilience/timeout 2"}, Not: []string{"endpoint/*"}},
		{Name: "guzzle verify off", Src: "<?php\nuse GuzzleHttp\\Client;\n$c = new Client(['base_uri' => 'https://x.example.com', 'verify' => false]);", Gaps: []string{"tls-verify-disabled"}},
		{Name: "symfony http client", Src: "<?php\nuse Symfony\\Component\\HttpClient\\HttpClient;\n$c = HttpClient::createForBaseUri('https://api.example.com', ['timeout' => 2.5]);",
			Want: []string{"dependency/http https://api.example.com", "resilience/timeout 2.5"}},
		{Name: "laravel without verifying", Src: "<?php\nHttp::withoutVerifying()->get('https://x.example.com');", Gaps: []string{"tls-verify-disabled"}},
		{Name: "mysql pdo", Src: "<?php\n$db = new PDO(\"mysql:host=db;dbname=shop;password=hunter2\");", Want: []string{"dependency/mysql db"}, Not: []string{"*hunter2*"}},
		{Name: "mysqli", Src: "<?php\n$m = new mysqli('mysql.internal', 'u', 'p', 'db');", Want: []string{"dependency/mysql mysql.internal"}},
		{Name: "predis", Src: "<?php\nuse Predis\\Client;\n$r = new Client(['host' => 'redis.internal', 'port' => 6379]);", Want: []string{"dependency/redis redis.internal"}},
		{Name: "phpredis", Src: "<?php\n$r = new \\Redis();\n$r->connect('cache', 6379, 1.5);", Want: []string{"dependency/redis Redis"}},
		{Name: "amqp", Src: "<?php\nuse PhpAmqpLib\\Connection\\AMQPStreamConnection;\n$c = new AMQPStreamConnection('rabbit', 5672, 'guest', 'guest');", Want: []string{"dependency/amqp rabbit"}},
		{Name: "rdkafka", Src: "<?php\n$conf = new RdKafka\\Conf();\n$conf->set('bootstrap.servers', 'kafka:9092');", Want: []string{"dependency/kafka kafka:9092"}},
		{Name: "aws", Src: "<?php\nuse Aws\\S3\\S3Client;\n$s3 = new S3Client(['region' => 'eu-west-1', 'version' => 'latest']);", Want: []string{"dependency/aws AWS SDK: s3"}},
		{Name: "grpc insecure", Src: "<?php\n$c = new Payments\\PaymentsClient('payments:50051', ['credentials' => Grpc\\ChannelCredentials::createInsecure()]);",
			Want: []string{"dependency/grpc payments:50051"}, Gaps: []string{"plaintext-grpc"}},
		{Name: "laravel job", Src: "<?php\nclass SendReceipt implements ShouldQueue\n{\n    public $tries = 5;\n    public $timeout = 120;\n}",
			Want: []string{"dependency/queue Laravel queue", "4 resilience/retry 5", "5 resilience/timeout 120"}},
		{Name: "config key", Src: "<?php\n$u = config('services.stripe.url');", Want: []string{"config/config-key services.stripe.url"}},
		{Name: "symfony option", Src: "<?php\nuse Symfony\\Component\\Console\\Input\\InputOption;\n$this->addOption('workers', 'w', InputOption::VALUE_REQUIRED, 'Worker count', 4);",
			Want: []string{"config/flag workers"}, Attrs: map[string]string{"config/flag workers|default": "4"}},
		{Name: "pennant", Src: "<?php\nuse Laravel\\Pennant\\Feature;\nif (Feature::active('new-checkout')) {}", Want: []string{"config/feature-flag new-checkout"}},
		{Name: "rate limiter", Src: "<?php\nRateLimiter::for('api', fn ($r) => Limit::perMinute(60));", Want: []string{"resilience/rate-limit api"}},
		{Name: "laravel 11 health", Src: "<?php\nreturn Application::configure(basePath: dirname(__DIR__))->withRouting(web: __DIR__.'/../routes/web.php', health: '/up')->create();",
			Want: []string{"endpoint/http /up", "entrypoint/app src/X.php"}},
		{Name: "swoole", Src: "<?php\n$s = new Swoole\\Http\\Server('0.0.0.0', 9501);", Want: []string{"listener/http 9501"}},
		{Name: "laravel database config", Path: "config/database.php", Src: "<?php\nreturn [\n  'default' => env('DB_CONNECTION', 'mysql'),\n  'host' => env('DB_HOST', 'db'),\n  'redis' => ['host' => env('REDIS_HOST', '127.0.0.1')],\n];",
			Want: []string{"4 dependency/mysql {DB_HOST}", "5 dependency/redis {REDIS_HOST}"}},
		{Name: "front controller", Path: "public/index.php", Src: "<?php\nrequire __DIR__.'/../vendor/autoload.php';", Want: []string{"entrypoint/main public/index.php"}},
	})
}

func TestNegatives(t *testing.T) {
	exttest.Run(t, New(), "src/X.php", []exttest.Case{
		{Name: "comments", None: true, Src: "<?php\n// Route::get('/x', fn () => 1);\n# getenv('A');\n/* new PDO('mysql:host=db'); */\n/** @Route(\"/y\") */\n"},
		{Name: "strings", None: true, Src: "<?php\n$s = \"Route::get('/x') getenv('A')\";\n$h = <<<EOT\nnew \\Redis(); curl_init('https://x');\nEOT;\n"},
		{Name: "html outside php", None: true, Src: "<html><body>Route::get('/x')</body></html>\n"},
		{Name: "collection get", Src: "<?php\n$items->get('key');\n$cache->get('/path');", Not: []string{"endpoint/*", "dependency/*"}},
	})
}

func TestMatch(t *testing.T) {
	e := New()
	for p, want := range map[string]bool{
		"app/Http/Controllers/OrderController.php": true,
		"routes/api.php":                          true,
		"tests/Feature/OrderTest.php":             false,
		"vendor/guzzlehttp/guzzle/src/Client.php": false,
		"resources/views/home.blade.php":          false,
		"storage/framework/views/abc.php":         false,
	} {
		if got := e.Match(p, false); got != want {
			t.Errorf("Match(%q) = %v, want %v", p, got, want)
		}
	}
}
