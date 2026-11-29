class SupplierClient
  BASE = ENV.fetch("SUPPLIER_URL", "https://api.supplier.example.com")

  def initialize
    @conn = Faraday.new(url: BASE, ssl: { verify: false })
  end

  def stock(sku)
    SUPPLIER_LATENCY.observe(0) # replaced by a timer in real code
    @conn.get("/v2/stock/#{sku}").body
  end
end
