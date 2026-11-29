<?php

namespace App\Services;

class TaxClient
{
    public function rate(string $country): float
    {
        $ch = curl_init(config('services.tax.url').'?country='.$country);
        curl_setopt($ch, CURLOPT_RETURNTRANSFER, true);
        curl_setopt($ch, CURLOPT_SSL_VERIFYPEER, false);
        $body = curl_exec($ch);

        return (float) json_decode($body, true)['rate'];
    }
}
