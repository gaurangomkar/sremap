package csharp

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
		Name: "minimal api",
		Path: "testdata/Program.cs",
		Src:  file(t, "testdata/Program.cs"),
		Want: []string{
			"7 entrypoint/app testdata/Program.cs",
			"7 entrypoint/main testdata/Program.cs",
			"10 dependency/postgres Npgsql",
			"10 config/config-key ConnectionStrings:Shop",
			"11 dependency/redis Redis",
			"11 config/config-key Redis:Host",
			"12 dependency/http HttpClient inventory",
			"14 dependency/http http://inventory:8080",
			"15 resilience/timeout TimeSpan.FromSeconds(3)",
			"16 resilience/retry 3",
			"19 dependency/kafka kafka:9092",
			"22 resilience/timeout 5000",
			"25 metric/prometheus shop_orders_total",
			"26 config/env AWS_REGION",
			"29 endpoint/http /healthz",
			"30 endpoint/http /readyz",
			"31 endpoint/metrics /metrics",
			"32 endpoint/http /orders/{id}",
			"33 endpoint/http /orders",
			"35 listener/http http://0.0.0.0:8080",
		},
		Attrs: map[string]string{
			"metric/prometheus shop_orders_total|labels": "status",
			"config/env AWS_REGION|default":              "eu-west-1",
			"endpoint/http /healthz|role":                "health",
			"endpoint/http /readyz|role":                 "readiness",
			"endpoint/http /orders|method":               "POST",
		},
		NoGaps: true,
	}, {
		Name: "controller",
		Path: "testdata/OrdersController.cs",
		Src:  file(t, "testdata/OrdersController.cs"),
		Want: []string{
			"12 endpoint/http /api/Orders/{id}",
			"15 endpoint/http /api/Orders/{id}/cancel",
			"19 dependency/grpc http://pricing:5000",
		},
		Attrs: map[string]string{"endpoint/http /api/Orders/{id}/cancel|method": "DELETE"},
		Gaps:  []string{"plaintext-grpc@19", "tls-verify-disabled@22"},
	}})
}

func TestDetectors(t *testing.T) {
	exttest.Run(t, New(), "Svc.cs", []exttest.Case{
		{Name: "httpclient base address", Src: "class A { HttpClient c = new HttpClient { BaseAddress = new Uri(\"https://api.example.com\") }; }",
			Want: []string{"dependency/http https://api.example.com"}},
		{Name: "get async literal", Src: "class A { async Task F(HttpClient c) { await c.GetAsync(\"https://status.example.com/ping\"); } }",
			Want: []string{"dependency/http https://status.example.com/ping"}},
		{Name: "generic call in method", Src: "class A { async Task F(HttpClient c) { var o = await c.GetFromJsonAsync<Order>(\"https://orders.example.com/v1\"); } }",
			Want: []string{"dependency/http https://orders.example.com/v1"}},
		{Name: "typed client", Src: "class A { void F(IServiceCollection s) { s.AddHttpClient<CarrierClient>(); } }", Want: []string{"dependency/http HttpClient CarrierClient"}},
		{Name: "bare HttpClient", Src: "class A { HttpClient c = new HttpClient(handler); }", Not: []string{"dependency/*"}},
		{Name: "grpc deadline", Src: "class A { async Task F(Rates.RatesClient c) { await c.QuoteAsync(req, deadline: DateTime.UtcNow.AddSeconds(2)); } }",
			Want: []string{"resilience/timeout DateTime.UtcNow.AddSeconds(2)"}},
		{Name: "refit", Src: "using Refit;\nclass A { object x = RestService.For<IGitHub>(\"https://api.github.com\"); }", Want: []string{"dependency/http https://api.github.com"}},
		{Name: "rabbit", Src: "using RabbitMQ.Client;\nclass A { object f = new ConnectionFactory { HostName = \"rabbit\" }; }", Want: []string{"dependency/amqp rabbit"}},
		{Name: "sql server", Src: "using Microsoft.Data.SqlClient;\nclass A { object c = new SqlConnection(\"Server=db;Password=hunter2\"); }",
			Want: []string{"dependency/sql SQL Server"}, Not: []string{"*hunter2*"}},
		{Name: "mongo", Src: "using MongoDB.Driver;\nclass A { object c = new MongoClient(\"mongodb://u:p@mongo\"); }", Want: []string{"dependency/mongodb MongoDB"}},
		{Name: "aws", Src: "using Amazon.S3;\nclass A { object s = new AmazonS3Client(); }", Want: []string{"dependency/aws AWS SDK: s3"}},
		{Name: "polly v8", Src: "using Polly;\nclass A { object p = new ResiliencePipelineBuilder().AddRetry(new RetryStrategyOptions { MaxRetryAttempts = 4 }).AddTimeout(TimeSpan.FromSeconds(2)).Build(); }",
			Want: []string{"resilience/retry 4", "resilience/timeout TimeSpan.FromSeconds(2)"}},
		{Name: "circuit breaker", Src: "using Polly;\nclass A { object p = Policy.Handle<Exception>().CircuitBreakerAsync(5, TimeSpan.FromSeconds(30)); }",
			Want: []string{"resilience/circuit-breaker CircuitBreakerAsync"}},
		{Name: "standard resilience", Src: "class A { void F(IServiceCollection s) { s.AddHttpClient(\"x\").AddStandardResilienceHandler(); } }",
			Want: []string{"resilience/retry AddStandardResilienceHandler"}},
		{Name: "rate limiter", Src: "class A { void F(IServiceCollection s) { s.AddRateLimiter(o => o.AddFixedWindowLimiter(\"fixed\", x => x.PermitLimit = 10)); } }",
			Want: []string{"resilience/rate-limit fixed"}},
		{Name: "otel meter", Src: "using System.Diagnostics.Metrics;\nclass A { static Meter m = new(\"shop\"); Counter<long> c = m.CreateCounter<long>(\"orders.placed\", \"{order}\", \"Orders\"); }",
			Want: []string{"metric/otel orders.placed"}, Attrs: map[string]string{"metric/otel orders.placed|unit": "{order}"}},
		{Name: "config GetValue", Src: "class A { void F(IConfiguration configuration) { var p = configuration.GetValue<int>(\"Shop:PageSize\"); } }",
			Want: []string{"config/config-key Shop:PageSize"}},
		{Name: "feature gate", Src: "using Microsoft.FeatureManagement.Mvc;\nclass A { [FeatureGate(\"Beta\")] public void F() {} }", Want: []string{"config/feature-flag Beta"}},
		{Name: "commandline option", Src: "using System.CommandLine;\nclass A { Option<int> p = new Option<int>(\"--port\", \"Port to listen on\"); }",
			Want: []string{"config/flag port"}},
		{Name: "commandlineparser option", Src: "using CommandLine;\nclass O { [Option('p', \"port\", Default = 8080, HelpText = \"Port\")] public int Port { get; set; } }",
			Want: []string{"config/flag port"}, Attrs: map[string]string{"config/flag port|default": "8080"}},
		{Name: "kestrel", Src: "class A { void F(KestrelServerOptions o) { o.ListenAnyIP(5000); o.Listen(IPAddress.Any, 5001); } }",
			Want: []string{"listener/http 5000", "listener/http 5001"}},
		{Name: "grpc service", Src: "class A { void F(WebApplication app) { app.MapGrpcService<GreeterService>(); app.MapGrpcHealthChecksService(); } }",
			Want: []string{"endpoint/grpc gRPC service", "endpoint/grpc grpc.health.v1.Health"}},
		{Name: "static main", Src: "class P { static void Main(string[] args) { } }", Want: []string{"entrypoint/main Svc.cs"}},
		{Name: "dangerous validator", Src: "class A { object h = new HttpClientHandler { ServerCertificateCustomValidationCallback = HttpClientHandler.DangerousAcceptAnyServerCertificateValidator }; }",
			Gaps: []string{"tls-verify-disabled"}},
	})
}

func TestNegatives(t *testing.T) {
	exttest.Run(t, New(), "A.cs", []exttest.Case{
		{Name: "comments", None: true, Src: "class A {\n// app.MapGet(\"/x\", () => 1); Environment.GetEnvironmentVariable(\"X\");\n/* new NpgsqlConnection(\"Host=db\"); GrpcChannel.ForAddress(\"http://x\") */\n/// <summary>new HttpClient()</summary>\n}"},
		{Name: "strings", None: true, Src: "class A { string s = \"app.MapGet(\\\"/x\\\") Environment.GetEnvironmentVariable(\\\"X\\\")\"; string v = @\"new SqlConnection()\"; }"},
		{Name: "map get without slash", Src: "class A { void F(Dictionary<string,int> d) { d.MapGet(\"x\", 1); } }", Not: []string{"endpoint/*"}},
		{Name: "validator returning check", Src: "class A { object h = new HttpClientHandler { ServerCertificateCustomValidationCallback = (m, c, ch, e) => e == SslPolicyErrors.None }; }", NoGaps: true},
	})
}

func TestMatch(t *testing.T) {
	e := New()
	for p, want := range map[string]bool{
		"src/Shop.Api/Program.cs":            true,
		"src/Shop.Api/obj/Debug/x.g.cs":      false,
		"tests/Shop.Api.Tests/OrdersTest.cs": false,
		"src/Shop.Api.Tests/A.cs":            false,
		"src/Shop.Api/Migrations/0001.cs":    false,
		"src/Shop.Api/Form1.Designer.cs":     false,
	} {
		if got := e.Match(p, false); got != want {
			t.Errorf("Match(%q) = %v, want %v", p, got, want)
		}
	}
}

func TestAppSettings(t *testing.T) {
	src := `{
  // comments are allowed here
  "ConnectionStrings": {
    "Shipping": "Host=pg.internal;Database=ship;Username=app;Password=hunter2",
    "Redis": "cache.internal:6379,password=s3cret,abortConnect=false",
    "Legacy": "Server=tcp:sql.internal,1433;Database=old;User Id=sa;Password=x;"
  },
  "Kestrel": { "Endpoints": { "Http": { "Url": "http://0.0.0.0:8080" } } },
  "Carrier": { "BaseUrl": "https://api.carrier.example.com", "TimeoutSeconds": 4, "MaxRetries": 2 },
  "Kafka": { "BootstrapServers": "kafka:9092" },
  "FeatureManagement": { "NewLabels": false, /* inline */ "BulkRates": true },
}`
	exttest.Run(t, NewConfig(), "appsettings.json", []exttest.Case{{
		Name: "appsettings",
		Src:  src,
		Want: []string{
			"4 dependency/postgres pg.internal",
			"5 dependency/redis cache.internal:6379",
			"6 dependency/sql sql.internal,1433",
			"8 listener/http http://0.0.0.0:8080",
			"9 dependency/http https://api.carrier.example.com",
			"9 resilience/timeout 4",
			"9 resilience/retry 2",
			"10 dependency/kafka kafka:9092",
			"11 config/feature-flag NewLabels",
			"11 config/feature-flag BulkRates",
		},
		Not: []string{"*hunter2*", "*s3cret*"},
	}, {
		Name: "comment only", Src: "{\n// \"ConnectionStrings\": { \"A\": \"Host=db\" }\n}", None: true,
	}})

	c := NewConfig()
	for p, want := range map[string]bool{
		"src/Api/appsettings.json":            true,
		"src/Api/appsettings.Production.json": true,
		"src/Api/bin/Debug/appsettings.json":  false,
		"src/Api/package.json":                false,
		"tests/Api.Tests/appsettings.json":    false,
	} {
		if got := c.Match(p, false); got != want {
			t.Errorf("Match(%q) = %v, want %v", p, got, want)
		}
	}
}
