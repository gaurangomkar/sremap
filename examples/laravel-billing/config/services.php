<?php

return [
    'gateway' => [
        'url' => env('GATEWAY_URL', 'https://api.gateway.example.com'),
        'key' => env('GATEWAY_KEY'),
    ],
    'tax' => [
        'url' => env('TAX_URL', 'https://tax.example.com/v1/rates'),
    ],
];
