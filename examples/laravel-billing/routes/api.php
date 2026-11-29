<?php

use App\Http\Controllers\InvoiceController;
use App\Http\Controllers\MetricsController;
use Illuminate\Support\Facades\Route;

Route::get('/metrics', MetricsController::class);

Route::prefix('v1')->middleware('throttle:120,1')->group(function () {
    Route::get('invoices/{invoice}', [InvoiceController::class, 'show']);
    Route::post('invoices', [InvoiceController::class, 'store']);
    Route::post('invoices/{invoice}/charge', [InvoiceController::class, 'charge']);
});
