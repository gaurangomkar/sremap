namespace Shipping.Api.Clients;

public class CarrierClient
{
    private readonly HttpClient _http;

    public CarrierClient(HttpClient http) => _http = http;

    public async Task<string> Track(string id)
    {
        var res = await _http.GetAsync($"v2/tracking/{id}");
        res.EnsureSuccessStatusCode();
        return await res.Content.ReadAsStringAsync();
    }
}
