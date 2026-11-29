package ruby

import (
	"os"
	"testing"

	"github.com/gaurangomkar/sremap/internal/extract/exttest"
)

func file(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestFixtures(t *testing.T) {
	exttest.Run(t, New(), "", []exttest.Case{{
		Name: "rails routes",
		Path: "config/routes.rb",
		Src:  file(t, "testdata/routes.rb"),
		Want: []string{
			"2 endpoint/http /up",
			"3 endpoint/http /readyz",
			"7 endpoint/http /api/v1/orders",
			"8 endpoint/http /api/v1/orders/:order_id/refund",
			"10 endpoint/http /api/v1/status",
		},
		Attrs: map[string]string{
			"endpoint/http /up|role":                               "health",
			"endpoint/http /readyz|role":                           "readiness",
			"endpoint/http /api/v1/orders/:order_id/refund|method": "POST",
		},
	}, {
		Name: "client",
		Path: "lib/client.rb",
		Src:  file(t, "testdata/client.rb"),
		Want: []string{
			"5 config/env PAYMENTS_URL",
			"6 config/env AWS_REGION",
			"8 dependency/http https://payments.example.com",
			"8 resilience/timeout 5",
			"8 resilience/timeout 2",
			"9 resilience/retry 3",
			"12 dependency/redis cache.internal",
			"12 config/env REDIS_PASSWORD",
			"13 dependency/http https://rates.example.com/latest",
			"15 dependency/http https://fx.example.com/rates",
			"16 dependency/aws AWS SDK: s3",
			"18 dependency/http ledger.internal",
			"20 resilience/timeout 10",
			"23 config/flag port",
			"26 entrypoint/main lib/client.rb",
		},
		Attrs: map[string]string{
			"config/env PAYMENTS_URL|default": "https://payments.example.com",
			"config/env AWS_REGION|default":   "eu-west-1",
			"config/flag port|help":           "Port to listen on",
		},
		Gaps: []string{"tls-verify-disabled@19"},
		Not:  []string{"dependency/http {uri}", "5 dependency/*"},
	}})
}

func TestDetectors(t *testing.T) {
	exttest.Run(t, New(), "app/x.rb", []exttest.Case{
		{Name: "httparty", Src: "class C\n  include HTTParty\n  base_uri \"https://api.github.com\"\n  default_timeout 4\nend",
			Want: []string{"dependency/http https://api.github.com", "resilience/timeout 4"}},
		{Name: "httparty get", Src: "HTTParty.get(\"https://status.example.com/ping\", timeout: 3)",
			Want: []string{"dependency/http https://status.example.com/ping", "resilience/timeout 3"}},
		{Name: "rest-client", Src: "RestClient.post(\"https://hooks.example.com/x\", body)", Want: []string{"dependency/http https://hooks.example.com/x"}},
		{Name: "pg", Src: "conn = PG.connect(host: \"pg.internal\", password: ENV[\"PGPASSWORD\"])", Want: []string{"dependency/postgres pg.internal", "config/env PGPASSWORD"}},
		{Name: "mysql2", Src: "Mysql2::Client.new(host: \"db\", password: \"hunter2\")", Want: []string{"dependency/mysql db"}, Not: []string{"*hunter2*"}},
		{Name: "sequel", Src: "DB = Sequel.connect(\"postgres://u:secret@db/app\")", Want: []string{"dependency/sql Sequel"}, Not: []string{"*secret*"}},
		{Name: "bunny", Src: "Bunny.new(host: \"rabbit\").start", Want: []string{"dependency/amqp rabbit"}},
		{Name: "kafka", Src: "Kafka.new([\"kafka1:9092\", \"kafka2:9092\"], client_id: \"shop\")", Want: []string{"dependency/kafka kafka1:9092,kafka2:9092"}},
		{Name: "rdkafka", Src: "Rdkafka::Config.new(\"bootstrap.servers\": \"kafka:9092\").producer", Want: []string{"dependency/kafka kafka:9092"}},
		{Name: "sidekiq job", Src: "class HardJob\n  include Sidekiq::Job\n  sidekiq_options queue: \"critical\", retry: 5\nend",
			Want: []string{"dependency/queue Sidekiq job", "dependency/queue critical", "resilience/retry 5"}},
		{Name: "retry_on", Src: "class J < ApplicationJob\n  retry_on Net::OpenTimeout, attempts: 4, wait: 5.seconds\nend", Want: []string{"resilience/retry 4"}},
		{Name: "circuitbox", Src: "Circuitbox.circuit(:payments, exceptions: [Timeout::Error])", Want: []string{"resilience/circuit-breaker payments"}},
		{Name: "rack attack", Src: "Rack::Attack.throttle(\"req/ip\", limit: 300, period: 5.minutes) { |r| r.ip }", Want: []string{"resilience/rate-limit req/ip"}},
		{Name: "rack timeout", Src: "use Rack::Timeout, service_timeout: 15", Want: []string{"resilience/timeout 15"}},
		{Name: "thor option", Src: "class CLI < Thor\n  option :workers, type: :numeric, default: 4, desc: \"Worker count\"\nend",
			Want: []string{"config/flag workers"}, Attrs: map[string]string{"config/flag workers|default": "4"}},
		{Name: "flipper", Src: "if Flipper.enabled?(:new_checkout, user)\nend", Want: []string{"config/feature-flag new_checkout"}},
		{Name: "prometheus client", Src: "C = Prometheus::Client::Counter.new(:orders_total, docstring: \"Orders\", labels: [:status])",
			Want: []string{"metric/prometheus orders_total"}, Attrs: map[string]string{"metric/prometheus orders_total|labels": "status"}},
		{Name: "prometheus registry", Src: "require 'prometheus/client'\nreg = Prometheus::Client.registry\nreg.histogram(:req_seconds, docstring: \"Latency\")",
			Want: []string{"metric/prometheus req_seconds"}},
		{Name: "yabeda", Src: "Yabeda.configure do\n  group :shop do\n    counter :orders_total, comment: \"Orders\", tags: [:status]\n  end\nend",
			Want: []string{"metric/yabeda orders_total"}},
		{Name: "statsd", Src: "StatsD.increment(\"checkout.started\")", Want: []string{"metric/statsd checkout.started"}},
		{Name: "exporter", Path: "config.ru", Src: "use Prometheus::Middleware::Exporter\nrun App", Want: []string{"endpoint/metrics /metrics", "entrypoint/rack config.ru"}},
		{Name: "sinatra", Src: "require 'sinatra'\nset :port, 4567\nget '/healthz' do\n  'ok'\nend\npost '/orders' do\nend",
			Want: []string{"listener/http 4567", "endpoint/http /healthz", "endpoint/http /orders"}, Attrs: map[string]string{"endpoint/http /healthz|role": "health"}},
		{Name: "grape", Src: "class API < Grape::API\n  resource :orders do\n    get do\n    end\n    route_param :id do\n      get do\n      end\n    end\n  end\nend",
			Want: []string{"endpoint/http /orders", "endpoint/http /orders/:id", "entrypoint/app app/x.rb"}},
		{Name: "puma", Path: "config/puma.rb", Src: "port ENV.fetch(\"PORT\") { 3000 }\nworkers 2", Want: []string{"listener/http 3000", "config/env PORT"}},
		{Name: "grpc stub", Src: "stub = Payments::Stub.new(\"payments:50051\", :this_channel_is_insecure)",
			Want: []string{"dependency/grpc payments:50051"}, Gaps: []string{"plaintext-grpc"}},
		{Name: "gemfile", Path: "Gemfile", Src: "source \"https://rubygems.org\"\ngem \"sidekiq\"\ngem \"prometheus-client\"",
			Want: []string{"dependency/queue Sidekiq", "telemetry/metrics-lib prometheus-client"}},
		{Name: "faraday ssl", Src: "Faraday.new(url: \"https://x.example.com\", ssl: { verify: false })", Gaps: []string{"tls-verify-disabled", "http-client-no-timeout"}},
		{Name: "faraday timeout in block", Src: "Faraday.new(url: \"https://x.example.com\") do |f|\n  f.options.timeout = 5\nend", NoGaps: true},
		{Name: "env fetch block default", Src: "x = ENV.fetch(\"WORKERS\") { 2 }", Want: []string{"config/env WORKERS"}, Attrs: map[string]string{"config/env WORKERS|default": "2"}},
	})
}

func TestNegatives(t *testing.T) {
	exttest.Run(t, New(), "app/x.rb", []exttest.Case{
		{Name: "comments", None: true, Src: "# Redis.new(host: \"x\")\n# ENV[\"SECRET\"]\n=begin\nFaraday.new(url: \"https://x\")\nget '/x' do\nend\n=end\n"},
		{Name: "strings", None: true, Src: "s = \"Redis.new(host: 'x') ENV['A'] Net::HTTP.get(URI('https://x'))\"\nh = <<~TXT\n  Faraday.new(url: \"https://y\")\nTXT\n"},
		{Name: "get outside routes", Src: "def show\n  get \"/x\"\nend\ncache.get(\"/y\")", Not: []string{"endpoint/*"}},
		{Name: "hash fetch", Src: "h = {}\nh.fetch(\"A\", 1)", Not: []string{"config/env*"}},
	})
}

func TestMatch(t *testing.T) {
	e := New()
	for p, want := range map[string]bool{
		"app/models/order.rb":         true,
		"Gemfile":                     true,
		"config.ru":                   true,
		"spec/models/order_spec.rb":   false,
		"test/order_test.rb":          false,
		"vendor/bundle/x.rb":          false,
		"db/migrate/2024_add.rb":      false,
		"lib/payments_services_pb.rb": false,
	} {
		if got := e.Match(p, false); got != want {
			t.Errorf("Match(%q) = %v, want %v", p, got, want)
		}
	}
}
