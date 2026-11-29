package com.shop.payments;

import io.github.resilience4j.circuitbreaker.annotation.CircuitBreaker;
import io.github.resilience4j.retry.annotation.Retry;
import java.time.Duration;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.web.client.RestTemplateBuilder;
import org.springframework.stereotype.Component;
import org.springframework.web.client.RestTemplate;

@Component
public class AcquirerClient {
    private final RestTemplate rest;

    public AcquirerClient(RestTemplateBuilder builder, @Value("${acquirer.base-url}") String baseUrl) {
        this.rest = builder
            .rootUri(baseUrl)
            .setConnectTimeout(Duration.ofSeconds(1))
            .setReadTimeout(Duration.ofSeconds(3))
            .build();
    }

    @Retry(name = "acquirer")
    @CircuitBreaker(name = "acquirer", fallbackMethod = "declined")
    public String authorize(String paymentId, long amountCents) {
        return rest.postForObject("/v1/authorizations", new Auth(paymentId, amountCents), String.class);
    }

    String declined(String paymentId, long amountCents, Throwable t) {
        return "declined";
    }

    record Auth(String id, long amount) {}
}
