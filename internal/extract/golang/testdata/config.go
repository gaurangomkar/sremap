package main

import (
	"flag"
	"os"
	"time"

	"github.com/alecthomas/kingpin/v2"
	"github.com/open-feature/go-sdk/openfeature"
	"github.com/spf13/viper"
)

type Config struct {
	DatabaseURL string `env:"DATABASE_URL,required"`
	Port        int    `envconfig:"PORT" default:"8080"`
	Ignored     string `json:"ignored"`
}

func setup() {
	addr := flag.String("listen", ":8080", "address to listen on")
	var timeout time.Duration
	flag.DurationVar(&timeout, "upstream.timeout", 5*time.Second, "timeout for upstream calls")
	_ = addr

	region := os.Getenv("AWS_REGION")
	_, _ = os.LookupEnv("LOG_LEVEL")
	_ = region

	retention := kingpin.Flag("data.retention", "How long to keep data.").Default("120h").Envar("APP_RETENTION").Duration()
	_ = retention

	_ = viper.GetString("server.port")

	client := openfeature.NewClient("app")
	_, _ = client.BooleanValue(nil, "new-checkout", false, openfeature.EvaluationContext{})
}

func main() { setup() }
