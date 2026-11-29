<?php

namespace App\Services;

use GuzzleHttp\Client;

class GatewayClient
{
    private Client $http;

    public function __construct()
    {
        $this->http = new Client([
            'base_uri' => config('services.gateway.url'),
            'timeout' => 10,
            'connect_timeout' => 2,
        ]);
    }

    public function charge(string $customer, int $cents): array
    {
        $res = $this->http->post('charges', ['json' => ['customer' => $customer, 'amount' => $cents]]);

        return json_decode((string) $res->getBody(), true);
    }
}
