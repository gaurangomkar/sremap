class WarehouseClient
  def initialize
    @conn = Faraday.new(url: "http://warehouse.internal:8080", request: { timeout: 2, open_timeout: 1 }) do |f|
      f.request :retry, max: 2, interval: 0.2
    end
  end

  def reserve(sku, qty)
    @conn.post("/reservations", { sku: sku, qty: qty }.to_json)
  end
end
