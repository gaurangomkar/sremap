namespace Shipping.Api.Clients;

public class LabelPrinter
{
    private readonly HttpClient _http;

    public LabelPrinter()
    {
        var handler = new HttpClientHandler
        {
            // the printer has a self-signed certificate
            ServerCertificateCustomValidationCallback = (msg, cert, chain, errors) => true,
        };
        _http = new HttpClient(handler);
    }

    public Task Print(string zpl) =>
        _http.PostAsync("https://printer.warehouse.local/print", new StringContent(zpl));
}
