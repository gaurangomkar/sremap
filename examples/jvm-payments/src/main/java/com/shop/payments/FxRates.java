package com.shop.payments;

import org.springframework.stereotype.Component;
import org.springframework.web.client.RestTemplate;

@Component
public class FxRates {
    // Built by hand without timeouts. sremap flags this.
    private final RestTemplate rest = new RestTemplate();

    public double rate(String from, String to) {
        String body = rest.getForObject("https://fx.example.com/latest?from=" + from + "&to=" + to, String.class);
        return Double.parseDouble(body);
    }
}
