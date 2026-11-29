package pricing

import (
	"net/http"
	"os"
)

const defaultBase = "https://pricing.example.com"

// Client talks to the pricing service.
type Client struct {
	http *http.Client
	base string
}

func New() *Client {
	base := os.Getenv("PRICING_URL")
	if base == "" {
		base = defaultBase
	}
	return &Client{http: &http.Client{}, base: base}
}

func (c *Client) Quote(sku string) (*http.Response, error) {
	return c.http.Get(defaultBase + "/v1/quote/" + sku)
}
