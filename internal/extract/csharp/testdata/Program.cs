using Confluent.Kafka;
using Microsoft.EntityFrameworkCore;
using Polly;
using Prometheus;
using StackExchange.Redis;

var builder = WebApplication.CreateBuilder(args);
var cfg = builder.Configuration;

builder.Services.AddDbContext<ShopDb>(o => o.UseNpgsql(cfg.GetConnectionString("Shop")));
builder.Services.AddSingleton<IConnectionMultiplexer>(ConnectionMultiplexer.Connect(cfg["Redis:Host"]!));
builder.Services.AddHttpClient("inventory", c =>
{
    c.BaseAddress = new Uri("http://inventory:8080");
    c.Timeout = TimeSpan.FromSeconds(3);
}).AddPolicyHandler(Policy.Handle<HttpRequestException>().WaitAndRetryAsync(3, i => TimeSpan.FromMilliseconds(200 * i)));
builder.Services.AddHealthChecks();

var producer = new ProducerBuilder<string, string>(new ProducerConfig
{
    BootstrapServers = "kafka:9092",
    MessageTimeoutMs = 5000,
}).Build();

var orders = Metrics.CreateCounter("shop_orders_total", "Orders placed.", new CounterConfiguration { LabelNames = new[] { "status" } });
var region = Environment.GetEnvironmentVariable("AWS_REGION") ?? "eu-west-1";

var app = builder.Build();
app.MapHealthChecks("/healthz");
app.MapHealthChecks("/readyz");
app.MapMetrics();
app.MapGet("/orders/{id}", (int id) => Results.Ok(id));
app.MapPost("/orders", async () => { orders.WithLabels("ok").Inc(); return Results.Created(); });
app.MapControllers();
app.Run("http://0.0.0.0:8080");
