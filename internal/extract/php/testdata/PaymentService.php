<?php

namespace App\Services;

use GuzzleHttp\Client;
use Illuminate\Support\Facades\Http;
use Prometheus\CollectorRegistry;

class PaymentService
{
    const LEDGER = 'https://ledger.example.com';

    private Client $client;

    public function __construct(CollectorRegistry $registry)
    {
        $this->client = new Client(['base_uri' => self::LEDGER, 'timeout' => 4, 'connect_timeout' => 1]);
        $this->charges = $registry->getOrRegisterCounter('payments', 'charges_total', 'Charges by result.', ['result']);
        $this->db = new \PDO('pgsql:host=pg.internal;dbname=payments', getenv('DB_USER'), getenv('DB_PASSWORD'));
    }

    public function fx(string $from): array
    {
        return Http::timeout(3)->retry(2, 200)->get("https://fx.example.com/latest?from={$from}")->json();
    }

    public function notify(): void
    {
        $ch = curl_init('https://hooks.example.com/payments');
        curl_setopt($ch, CURLOPT_SSL_VERIFYPEER, false);
        curl_setopt($ch, CURLOPT_TIMEOUT, 5);
        $region = $_ENV['AWS_REGION'] ?? 'eu-west-1';
        $level = env('LOG_LEVEL', 'info');
    }
}
