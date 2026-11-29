class RestockJob
  include Sidekiq::Job
  sidekiq_options queue: "restock", retry: 5

  def perform(sku)
    return unless Flipper.enabled?(:auto_restock)

    stock = SupplierClient.new.stock(sku)
    Rails.logger.info("restock #{sku}: #{stock}")
  end
end
