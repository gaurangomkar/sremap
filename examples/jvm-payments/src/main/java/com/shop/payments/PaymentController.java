package com.shop.payments;

import io.micrometer.core.instrument.Counter;
import io.micrometer.core.instrument.MeterRegistry;
import io.micrometer.core.instrument.Timer;
import org.springframework.kafka.core.KafkaTemplate;
import org.springframework.web.bind.annotation.*;

@RestController
@RequestMapping("/api/payments")
public class PaymentController {
    private static final String TOPIC = "payments.authorized";

    private final AcquirerClient acquirer;
    private final KafkaTemplate<String, String> kafka;
    private final Counter authorized;
    private final Timer authTimer;

    public PaymentController(AcquirerClient acquirer, KafkaTemplate<String, String> kafka, MeterRegistry registry) {
        this.acquirer = acquirer;
        this.kafka = kafka;
        this.authorized = Counter.builder("payments.authorized")
            .description("Payments the acquirer approved")
            .tag("currency", "EUR")
            .register(registry);
        this.authTimer = Timer.builder("payments.acquirer.latency")
            .description("Time spent waiting on the acquirer")
            .register(registry);
    }

    @PostMapping
    public String create(@RequestBody PaymentRequest req) {
        String result = authTimer.record(() -> acquirer.authorize(req.id(), req.amountCents()));
        kafka.send(TOPIC, req.id(), result);
        authorized.increment();
        return result;
    }

    @GetMapping("/{id}")
    public String get(@PathVariable String id) {
        return id;
    }

    record PaymentRequest(String id, long amountCents) {}
}
