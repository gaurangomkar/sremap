using Confluent.Kafka;

namespace Shipping.Api;

public class ShipmentPublisher : BackgroundService
{
    private readonly IProducer<string, string> _producer;

    public ShipmentPublisher(IConfiguration config)
    {
        _producer = new ProducerBuilder<string, string>(new ProducerConfig
        {
            BootstrapServers = config["Kafka:BootstrapServers"],
            Acks = Acks.All,
            MessageTimeoutMs = 10000,
        }).Build();
    }

    protected override async Task ExecuteAsync(CancellationToken ct)
    {
        while (!ct.IsCancellationRequested)
        {
            await Task.Delay(TimeSpan.FromSeconds(30), ct);
        }
    }
}
