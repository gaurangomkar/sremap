package com.shop.orders;

import io.github.resilience4j.circuitbreaker.annotation.CircuitBreaker;
import io.github.resilience4j.retry.annotation.Retry;
import io.grpc.ManagedChannel;
import io.grpc.ManagedChannelBuilder;
import io.micrometer.core.instrument.Counter;
import io.micrometer.core.instrument.MeterRegistry;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.time.Duration;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.SpringApplication;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.kafka.annotation.KafkaListener;
import org.springframework.web.bind.annotation.*;
import org.springframework.web.client.RestTemplate;
import software.amazon.awssdk.services.sqs.SqsClient;

@SpringBootApplication
@RestController
@RequestMapping("/api/orders")
public class OrderController {
    private static final String INVENTORY = "http://inventory:8080";

    @Value("${payments.url:http://payments:8080}")
    private String paymentsUrl;

    private final Counter created;
    private final RestTemplate rest = new RestTemplate();

    OrderController(MeterRegistry registry) {
        created = Counter.builder("orders.created")
            .description("Orders accepted")
            .tag("channel", "web")
            .register(registry);
    }

    public static void main(String[] args) {
        SpringApplication.run(OrderController.class, args);
    }

    @GetMapping("/{id}")
    public String get(@PathVariable String id) {
        return rest.getForObject(INVENTORY + "/items/" + id, String.class);
    }

    @PostMapping
    @Retry(name = "payments")
    @CircuitBreaker(name = "payments")
    public void create() throws Exception {
        HttpClient client = HttpClient.newBuilder().connectTimeout(Duration.ofSeconds(2)).build();
        HttpRequest req = HttpRequest.newBuilder(URI.create("https://fraud.internal/check"))
            .timeout(Duration.ofSeconds(3)).build();
        String region = System.getenv("AWS_REGION");
        SqsClient sqs = SqsClient.builder().build();
        ManagedChannel ch = ManagedChannelBuilder.forAddress("stock", 50051).usePlaintext().build();
        created.increment();
    }

    @KafkaListener(topics = "orders.paid", groupId = "orders")
    public void onPaid(String msg) {}
}
