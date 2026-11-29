using Grpc.Net.Client;
using Microsoft.AspNetCore.Mvc;

namespace Shop.Api;

[ApiController]
[Route("api/[controller]")]
public class OrdersController : ControllerBase
{
    private const string PricingUrl = "http://pricing:5000";

    [HttpGet("{id}")]
    public IActionResult Get(int id) => Ok();

    [HttpDelete]
    [Route("{id}/cancel")]
    public IActionResult Cancel(int id)
    {
        var channel = GrpcChannel.ForAddress(PricingUrl);
        var handler = new HttpClientHandler
        {
            ServerCertificateCustomValidationCallback = (m, c, ch, e) => true,
        };
        return Ok();
    }
}
