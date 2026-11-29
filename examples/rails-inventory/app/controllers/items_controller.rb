class ItemsController < ApplicationController
  def reserve
    ok = WarehouseClient.new.reserve(params[:id], params[:qty].to_i)
    RESERVATIONS.increment(labels: { outcome: ok ? "ok" : "failed" })
    head(ok ? :accepted : :conflict)
  end
end
