require "faraday"
require "redis"
require "optparse"

API = ENV.fetch("PAYMENTS_URL", "https://payments.example.com")
region = ENV["AWS_REGION"] || "eu-west-1"

conn = Faraday.new(url: API, request: { timeout: 5, open_timeout: 2 }) do |f|
  f.request :retry, max: 3, interval: 0.5
end

redis = Redis.new(host: "cache.internal", port: 6379, password: ENV["REDIS_PASSWORD"])
uri = URI("https://rates.example.com/latest")
Net::HTTP.get(uri)
Net::HTTP.get_response(URI("https://fx.example.com/rates"))
s3 = Aws::S3::Client.new(region: region)

http = Net::HTTP.new("ledger.internal", 443)
http.verify_mode = OpenSSL::SSL::VERIFY_NONE
http.read_timeout = 10

OptionParser.new do |opts|
  opts.on("-p", "--port PORT", Integer, "Port to listen on")
end.parse!

if __FILE__ == $0
  puts "ok"
end
