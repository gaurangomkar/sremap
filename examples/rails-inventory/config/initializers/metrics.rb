require "prometheus/client"

registry = Prometheus::Client.registry

RESERVATIONS = registry.counter(
  :inventory_reservations_total,
  docstring: "Stock reservations by outcome.",
  labels: [:outcome]
)

SUPPLIER_LATENCY = registry.histogram(
  :inventory_supplier_request_seconds,
  docstring: "Time spent waiting on the supplier API."
)
