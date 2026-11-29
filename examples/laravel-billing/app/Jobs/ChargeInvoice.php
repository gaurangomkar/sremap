<?php

namespace App\Jobs;

use App\Services\GatewayClient;
use Illuminate\Contracts\Queue\ShouldQueue;
use Illuminate\Foundation\Queue\Queueable;

class ChargeInvoice implements ShouldQueue
{
    use Queueable;

    public $tries = 5;

    public $timeout = 60;

    public function __construct(public int $invoiceId)
    {
        $this->onQueue('billing');
    }

    public function handle(GatewayClient $gateway): void
    {
        $gateway->charge('cus_'.$this->invoiceId, 1000);
    }
}
