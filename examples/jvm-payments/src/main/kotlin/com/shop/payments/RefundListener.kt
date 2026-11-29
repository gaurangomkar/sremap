package com.shop.payments

import org.springframework.kafka.annotation.KafkaListener
import org.springframework.stereotype.Component

@Component
class RefundListener(private val acquirer: AcquirerClient) {
    private val batchSize = System.getenv("REFUND_BATCH_SIZE")?.toInt() ?: 50

    @KafkaListener(topics = ["payments.refund-requested"], groupId = "payments")
    fun onRefund(paymentId: String) {
        acquirer.authorize(paymentId, 0)
    }
}
