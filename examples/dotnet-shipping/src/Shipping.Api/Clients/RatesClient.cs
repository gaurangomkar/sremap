using Grpc.Net.Client;

namespace Shipping.Api.Clients;

public class RatesClient
{
    private readonly GrpcChannel _channel = GrpcChannel.ForAddress("http://rates.internal:5001");

    public async Task<decimal> Quote(double weight, string destination)
    {
        var client = new Rates.RatesClient(_channel);
        var reply = await client.QuoteAsync(new QuoteRequest { Weight = weight, Destination = destination },
            deadline: DateTime.UtcNow.AddSeconds(2));
        return (decimal)reply.Amount;
    }
}
