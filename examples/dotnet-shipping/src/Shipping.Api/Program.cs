using Microsoft.EntityFrameworkCore;
using OpenTelemetry.Trace;
using Polly;
using Prometheus;
using Serilog;
using Shipping.Api.Clients;
using StackExchange.Redis;

var builder = WebApplication.CreateBuilder(args);
var config = builder.Configuration;

builder.Host.UseSerilog((ctx, lc) => lc.ReadFrom.Configuration(ctx.Configuration));

builder.Services.AddDbContext<ShippingDb>(o => o.UseNpgsql(config.GetConnectionString("Shipping")));
builder.Services.AddSingleton<IConnectionMultiplexer>(_ =>
    ConnectionMultiplexer.Connect(config.GetConnectionString("Redis")!));

builder.Services.AddHttpClient<CarrierClient>(c =>
{
    c.BaseAddress = new Uri(config["Carrier:BaseUrl"]!);
    c.Timeout = TimeSpan.FromSeconds(config.GetValue<int>("Carrier:TimeoutSeconds"));
})
.AddTransientHttpErrorPolicy(p => p.WaitAndRetryAsync(3, i => TimeSpan.FromMilliseconds(250 * i)));

builder.Services.AddHttpClient<LabelPrinter>();
builder.Services.AddSingleton<RatesClient>();
builder.Services.AddHostedService<ShipmentPublisher>();

builder.Services.AddOpenTelemetry().WithTracing(t => t
    .AddAspNetCoreInstrumentation()
    .AddOtlpExporter(o => o.Endpoint = new Uri(Environment.GetEnvironmentVariable("OTEL_EXPORTER_OTLP_ENDPOINT") ?? "http://otel-collector:4317")));

builder.Services.AddHealthChecks()
    .AddNpgSql(config.GetConnectionString("Shipping")!)
    .AddRedis(config.GetConnectionString("Redis")!);
builder.Services.AddControllers();

var app = builder.Build();

app.UseHttpMetrics();
app.MapMetrics();
app.MapHealthChecks("/health/live", new() { Predicate = _ => false });
app.MapHealthChecks("/health/ready");
app.MapControllers();
app.MapGet("/", () => "shipping");

app.Run();
