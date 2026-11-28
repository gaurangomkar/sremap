package golang

import (
	"testing"

	"github.com/gaurangomkar/sremap/internal/inventory"
)

func TestConfig(t *testing.T) {
	res := extractFixture(t, "config.go")

	listen := mustFind(t, res, inventory.KindConfig, "flag", "listen")
	if listen.Attrs["default"] != `":8080"` || listen.Detail != "address to listen on" {
		t.Errorf("listen flag: %+v", listen)
	}
	to := mustFind(t, res, inventory.KindConfig, "flag", "upstream.timeout")
	if to.Attrs["default"] != "5 * time.Second" || to.Attrs["type"] != "Duration" {
		t.Errorf("timeout flag: %+v", to)
	}

	ret := mustFind(t, res, inventory.KindConfig, "flag", "data.retention")
	if ret.Attrs["default"] != "120h" || ret.Attrs["envar"] != "APP_RETENTION" || ret.Attrs["type"] != "Duration" {
		t.Errorf("kingpin flag: %+v", ret.Attrs)
	}

	for _, env := range []string{"AWS_REGION", "LOG_LEVEL", "APP_RETENTION", "DATABASE_URL", "PORT"} {
		mustFind(t, res, inventory.KindConfig, "env", env)
	}
	db := mustFind(t, res, inventory.KindConfig, "env", "DATABASE_URL")
	if db.Attrs["required"] != "true" {
		t.Errorf("DATABASE_URL should be required: %+v", db.Attrs)
	}
	if len(find(res, inventory.KindConfig, "env", "ignored")) != 0 {
		t.Error("json tag should not be an env var")
	}

	mustFind(t, res, inventory.KindConfig, "config-key", "server.port")
	ff := mustFind(t, res, inventory.KindConfig, "feature-flag", "new-checkout")
	if ff.Confidence != inventory.Heuristic {
		t.Errorf("feature flag should be heuristic")
	}
	mustFind(t, res, inventory.KindConfig, "config-lib", "kingpin")
}
