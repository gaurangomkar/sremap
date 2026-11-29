<?php

use App\Http\Controllers\OrderController;
use Illuminate\Support\Facades\Route;

Route::get('/healthz', fn () => 'ok');

Route::prefix('api')->middleware('throttle:60,1')->group(function () {
    Route::get('orders/{id}', [OrderController::class, 'show']);
    Route::post('orders', [OrderController::class, 'store']);
    Route::group(['prefix' => 'v2'], function () {
        Route::apiResource('refunds', RefundController::class);
    });
});
