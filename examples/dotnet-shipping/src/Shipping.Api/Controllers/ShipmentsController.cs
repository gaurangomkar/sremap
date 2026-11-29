using Microsoft.AspNetCore.Mvc;
using Prometheus;
using Shipping.Api.Clients;

namespace Shipping.Api.Controllers;

[ApiController]
[Route("api/[controller]")]
public class ShipmentsController : ControllerBase
{
    private static readonly Counter Created = Metrics.CreateCounter(
        "shipping_shipments_created_total", "Shipments created.",
        new CounterConfiguration { LabelNames = new[] { "carrier" } });

    private static readonly Histogram QuoteSeconds = Metrics.CreateHistogram(
        "shipping_quote_seconds", "Time to get a rate quote.");

    private readonly CarrierClient _carrier;
    private readonly RatesClient _rates;

    public ShipmentsController(CarrierClient carrier, RatesClient rates)
    {
        _carrier = carrier;
        _rates = rates;
    }

    [HttpGet("{id}")]
    public async Task<IActionResult> Get(string id) => Ok(await _carrier.Track(id));

    [HttpPost]
    public async Task<IActionResult> Create(ShipmentRequest req)
    {
        using (QuoteSeconds.NewTimer())
        {
            var quote = await _rates.Quote(req.Weight, req.Destination);
        }
        Created.WithLabels(req.Carrier).Inc();
        return Accepted();
    }

    [HttpPost("{id}/labels")]
    public IActionResult PrintLabel(string id) => Accepted();
}
