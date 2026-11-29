<?php

namespace App\Http\Controllers;

use App\Jobs\ChargeInvoice;
use Prometheus\CollectorRegistry;

class InvoiceController
{
    public function __construct(private CollectorRegistry $registry)
    {
    }

    public function charge(int $invoice)
    {
        $this->registry
            ->getOrRegisterCounter('billing', 'charges_queued_total', 'Charges sent to the queue.', ['source'])
            ->inc(['api']);
        ChargeInvoice::dispatch($invoice);

        return response()->noContent(202);
    }
}
