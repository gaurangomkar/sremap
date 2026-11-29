package jvm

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

func TestJavaFixture(t *testing.T) {
	exttest.Run(t, NewJava(), "", []exttest.Case{{
		Name: "OrderController",
		Path: "testdata/OrderController.java",
		Src:  file(t, "testdata/OrderController.java"),
		Want: []string{
			"21 entrypoint/app testdata/OrderController.java",
			"40 entrypoint/main testdata/OrderController.java",
			"27 config/config-key payments.url",
			"34 metric/micrometer orders.created",
			"44 endpoint/http /api/orders/{id}",
			"46 dependency/http http://inventory:8080/items/{id}",
			"49 endpoint/http /api/orders",
			"50 resilience/retry payments",
			"51 resilience/circuit-breaker payments",
			"53 resilience/timeout Duration.ofSeconds(2)",
			"54 dependency/http https://fraud.internal/check",
			"55 resilience/timeout Duration.ofSeconds(3)",
			"56 config/env AWS_REGION",
			"57 dependency/aws AWS SDK: sqs",
			"58 dependency/grpc stock",
			"62 dependency/kafka topic orders.paid",
		},
		Attrs: map[string]string{
			"metric/micrometer orders.created|labels": "channel",
			"metric/micrometer orders.created|type":   "counter",
			"config/config-key payments.url|default":  "http://payments:8080",
			"endpoint/http /api/orders|method":        "POST",
		},
		Gaps: []string{"http-client-no-timeout@31", "plaintext-grpc@58"},
	}})
}

func TestKotlinFixture(t *testing.T) {
	exttest.Run(t, NewKotlin(), "", []exttest.Case{{
		Name: "ktor",
		Path: "testdata/Main.kt",
		Src:  file(t, "testdata/Main.kt"),
		Want: []string{
			"13 entrypoint/main testdata/Main.kt",
			"14 config/env PORT",
			"15 dependency/redis redis://cache:6379",
			"16 dependency/http Ktor client",
			"17 resilience/timeout 5000",
			"19 listener/http {port}",
			"21 endpoint/http /healthz",
			"23 endpoint/http /api/cart/{id}",
			"24 endpoint/http /api/cart",
		},
		Attrs: map[string]string{"endpoint/http /healthz|role": "health", "endpoint/http /api/cart|method": "POST"},
	}})
}

func TestSpringConfig(t *testing.T) {
	exttest.Run(t, NewConfig(), "", []exttest.Case{{
		Name: "application.yml",
		Path: "testdata/application.yml",
		Src:  file(t, "testdata/application.yml"),
		Want: []string{
			"2 config/env PORT",
			"2 listener/http 8080",
			"5 config/env DB_HOST",
			"5 dependency/postgres db:5432",
			"7 resilience/timeout 3000",
			"9 dependency/kafka kafka:9092",
			"18 endpoint/http /actuator/health/liveness",
			"18 endpoint/http /actuator/health/readiness",
			"23 resilience/retry payments max-attempts=3",
			"25 dependency/http https://payments.example.com",
		},
		Gaps: []string{"actuator-exposes-sensitive@14"},
	}, {
		Name: "pom.xml",
		Path: "testdata/pom.xml",
		Src:  file(t, "testdata/pom.xml"),
		Want: []string{"5 endpoint/http /actuator/health", "9 endpoint/http /actuator/prometheus"},
	}, {
		Name: "properties",
		Path: "src/main/resources/application.properties",
		Src: "# server.port=1\nserver.port=9090\nspring.data.redis.host=${REDIS_HOST:cache}\n" +
			"spring.datasource.url=jdbc:mysql://user:pw@mysql.internal:3306/shop\nfeign.client.config.default.read-timeout=2000\n",
		Want: []string{"2 listener/http 9090", "3 dependency/redis cache", "3 config/env REDIS_HOST",
			"4 dependency/mysql mysql.internal:3306", "5 resilience/timeout 2000"},
		Not: []string{"listener/http 1"},
	}})
}

func TestConfigMatch(t *testing.T) {
	c := NewConfig()
	for p, want := range map[string]bool{
		"src/main/resources/application.yml":       true,
		"src/main/resources/application-prod.yaml": true,
		"bootstrap.properties":                     true,
		"pom.xml":                                  true,
		"build.gradle.kts":                         true,
		"src/test/resources/application.yml":       false,
		"config.yml":                               false,
	} {
		if got := c.Match(p, false); got != want {
			t.Errorf("Match(%q) = %v, want %v", p, got, want)
		}
	}
	if NewKotlin().Match("build.gradle.kts", false) {
		t.Error("Kotlin should leave build.gradle.kts alone")
	}
}

func TestJDBCTarget(t *testing.T) {
	for in, want := range map[string][2]string{
		"jdbc:postgresql://db:5432/shop?password=x": {"postgres", "db:5432"},
		"jdbc:mysql://u:p@mysql:3306/x":             {"mysql", "mysql:3306"},
		"jdbc:sqlserver://sql1;databaseName=x":      {"sql", "sql1"},
		"jdbc:h2:mem:test":                          {"sql", "h2"},
		"not a url":                                 {"sql", "JDBC"},
	} {
		cat, target := JDBCTarget(in)
		if cat != want[0] || target != want[1] {
			t.Errorf("JDBCTarget(%q) = %s %s, want %v", in, cat, target, want)
		}
	}
}

// Java detectors, one or two cases each.
func TestJavaDetectors(t *testing.T) {
	imp := "import org.springframework.web.bind.annotation.*;\n"
	exttest.Run(t, NewJava(), "src/main/java/A.java", []exttest.Case{
		// HTTP clients
		{Name: "webclient", Src: "import org.springframework.web.reactive.function.client.WebClient;\nclass A { WebClient c = WebClient.builder().baseUrl(\"http://users:8080\").build(); }",
			Want: []string{"dependency/http http://users:8080"}},
		{Name: "okhttp", Src: "import okhttp3.*;\nclass A { void f() { new Request.Builder().url(\"https://api.example.com/x\").build(); } }",
			Want: []string{"dependency/http https://api.example.com/x"}},
		{Name: "feign", Src: "import org.springframework.cloud.openfeign.FeignClient;\n@FeignClient(name = \"billing\", url = \"${billing.url}\")\ninterface Billing {}",
			Want: []string{"dependency/http ${billing.url}"}},
		{Name: "retrofit", Src: "import retrofit2.Retrofit;\nclass A { Object r = new Retrofit.Builder().baseUrl(\"https://gh.example.com/\").build(); }",
			Want: []string{"dependency/http https://gh.example.com/"}},
		// servers and routes
		{Name: "jaxrs", Src: "import jakarta.ws.rs.*;\n@Path(\"/v1\")\nclass R {\n@GET\n@Path(\"/ping\")\npublic String p() { return \"\"; } }",
			Want: []string{"endpoint/http /v1/ping"}, Attrs: map[string]string{"endpoint/http /v1/ping|role": "health"}},
		{Name: "request mapping method", Src: imp + "@RestController\nclass A {\n@RequestMapping(value = \"/x\", method = RequestMethod.PUT)\nvoid x() {} }",
			Want: []string{"endpoint/http /x"}, Attrs: map[string]string{"endpoint/http /x|method": "PUT"}},
		{Name: "class prefix only", Src: imp + "@RestController\n@RequestMapping(\"/api\")\nclass A {\n@GetMapping\nvoid list() {} }",
			Want: []string{"endpoint/http /api"}, Not: []string{"endpoint/http /"}},
		{Name: "micronaut", Src: "import io.micronaut.http.annotation.*;\n@Controller(\"/books\")\nclass B {\n@Get(\"/{id}\")\nString g() { return null; } }",
			Want: []string{"endpoint/http /books/{id}"}},
		{Name: "javalin", Src: "import io.javalin.Javalin;\nclass A { void m() { var app = Javalin.create().start(7070); app.get(\"/healthz\", ctx -> ctx.result(\"ok\")); } }",
			Want: []string{"endpoint/http /healthz", "listener/http 7070"}},
		// data stores and queues
		{Name: "jdbc", Src: "import java.sql.DriverManager;\nclass A { void f() throws Exception { DriverManager.getConnection(\"jdbc:postgresql://pg:5432/x\", \"u\", \"secret\"); } }",
			Want: []string{"dependency/postgres pg:5432"}, Not: []string{"*secret*"}},
		{Name: "hikari", Src: "import com.zaxxer.hikari.HikariConfig;\nclass A { void f() { HikariConfig c = new HikariConfig(); c.setJdbcUrl(\"jdbc:mysql://my:3306/db\"); c.setConnectionTimeout(3000); } }",
			Want: []string{"dependency/mysql my:3306", "resilience/timeout 3000"}},
		{Name: "jedis", Src: "import redis.clients.jedis.Jedis;\nclass A { Jedis j = new Jedis(\"cache\", 6379); }", Want: []string{"dependency/redis cache"}},
		{Name: "kafka props", Src: "import org.apache.kafka.clients.producer.*;\nclass A { void f(java.util.Properties p) { p.put(ProducerConfig.BOOTSTRAP_SERVERS_CONFIG, \"k1:9092\"); new KafkaProducer<String, String>(p); } }",
			Want: []string{"dependency/kafka k1:9092", "dependency/kafka Kafka"}},
		{Name: "rabbit listener", Src: "import org.springframework.amqp.rabbit.annotation.RabbitListener;\nclass A { @RabbitListener(queues = \"emails\") void on(String m) {} }",
			Want: []string{"dependency/amqp queue emails"}},
		{Name: "mongo uri not shown", Src: "import com.mongodb.client.MongoClients;\nclass A { Object c = MongoClients.create(\"mongodb://admin:hunter2@mongo/x\"); }",
			Want: []string{"dependency/mongodb MongoDB"}, Not: []string{"*hunter2*"}},
		{Name: "aws v1", Src: "import com.amazonaws.services.s3.AmazonS3ClientBuilder;\nclass A { Object s = AmazonS3ClientBuilder.standard().build(); }",
			Want: []string{"dependency/aws AWS SDK: s3"}},
		// gRPC
		{Name: "grpc server", Src: "import io.grpc.ServerBuilder;\nimport io.grpc.protobuf.services.HealthStatusManager;\nclass A { void f() { ServerBuilder.forPort(9090).build(); new HealthStatusManager(); } }",
			Want: []string{"listener/grpc 9090", "endpoint/grpc grpc.health.v1.Health"}},
		// metrics
		{Name: "prometheus simpleclient", Src: "import io.prometheus.client.Counter;\nclass A { static final Counter c = Counter.build().name(\"jobs_total\").help(\"Jobs.\").labelNames(\"queue\", \"result\").register(); }",
			Want: []string{"metric/prometheus jobs_total"}, Attrs: map[string]string{"metric/prometheus jobs_total|labels": "queue,result"}},
		{Name: "otel", Src: "import io.opentelemetry.api.metrics.Meter;\nclass A { void f(Meter m) { m.histogramBuilder(\"http.server.duration\").setUnit(\"ms\").build(); } }",
			Want: []string{"metric/otel http.server.duration"}, Attrs: map[string]string{"metric/otel http.server.duration|unit": "ms"}},
		{Name: "timed", Src: "import io.micrometer.core.annotation.Timed;\nclass A { @Timed(value = \"checkout.time\") void c() {} }", Want: []string{"metric/micrometer checkout.time"}},
		// config and flags
		{Name: "config props", Src: "import org.springframework.boot.context.properties.ConfigurationProperties;\n@ConfigurationProperties(prefix = \"shop.payments\")\nclass P {}",
			Want: []string{"config/config-key shop.payments.*"}},
		{Name: "picocli", Src: "import picocli.CommandLine.Option;\nclass C { @Option(names = {\"-p\", \"--port\"}, defaultValue = \"8080\", description = \"Port\") int port; }",
			Want: []string{"config/flag port"}, Attrs: map[string]string{"config/flag port|default": "8080"}},
		{Name: "getenv constant", Src: "class A { static final String K = \"API_KEY\"; String k = System.getenv(K); }", Want: []string{"config/env API_KEY"}},
		// resilience
		{Name: "spring retry", Src: "import org.springframework.retry.annotation.Retryable;\nclass A { @Retryable(maxAttempts = 4) void f() {} }", Want: []string{"resilience/retry 4"}},
		{Name: "r4j config", Src: "import io.github.resilience4j.retry.RetryConfig;\nclass A { Object c = RetryConfig.custom().maxAttempts(5).build(); }", Want: []string{"resilience/retry 5"}},
		// gaps
		{Name: "trust all", Src: "import io.netty.handler.ssl.util.InsecureTrustManagerFactory;\nclass A { Object t = InsecureTrustManagerFactory.INSTANCE; }", Gaps: []string{"tls-verify-disabled"}},
		{Name: "rest template with builder", Src: "import org.springframework.boot.web.client.RestTemplateBuilder;\nclass A { Object r = new RestTemplateBuilder().setConnectTimeout(java.time.Duration.ofSeconds(1)).build(); }",
			NoGaps: true},
	})
}

func TestKotlinDetectors(t *testing.T) {
	exttest.Run(t, NewKotlin(), "src/main/kotlin/A.kt", []exttest.Case{
		{Name: "spring", Src: "import org.springframework.web.bind.annotation.*\n@RestController\n@RequestMapping(\"/v2\")\nclass C {\n  @PostMapping(\"/orders\")\n  fun create() {}\n}",
			Want: []string{"endpoint/http /v2/orders"}},
		{Name: "runApplication", Src: "import org.springframework.boot.runApplication\nfun main(args: Array<String>) { runApplication<App>(*args) }",
			Want: []string{"entrypoint/app src/main/kotlin/A.kt", "entrypoint/main src/main/kotlin/A.kt"}},
		{Name: "micrometer", Src: "import io.micrometer.core.instrument.Timer\nval t = Timer.builder(\"jobs.duration\").tag(\"queue\", \"q\").register(registry)",
			Want: []string{"metric/micrometer jobs.duration"}, Attrs: map[string]string{"metric/micrometer jobs.duration|labels": "queue"}},
		{Name: "named args", Src: "import io.github.resilience4j.retry.annotation.Retry\nclass S { @Retry(name = \"inventory\") fun f() {} }", Want: []string{"resilience/retry inventory"}},
		{Name: "template string", Src: "import org.springframework.web.client.RestTemplate\nclass A(val rt: RestTemplate, val host: String) { fun f() = rt.getForObject(\"http://$host/x\", String::class.java) }",
			Want: []string{"dependency/http http://{host}/x"}},
		{Name: "grpc plaintext", Src: "import io.grpc.ManagedChannelBuilder\nval ch = ManagedChannelBuilder.forTarget(\"dns:///stock:50051\").usePlaintext().build()",
			Want: []string{"dependency/grpc dns:///stock:50051"}, Gaps: []string{"plaintext-grpc"}},
	})
}

// Code that only appears in comments or strings must not be reported.
func TestNegatives(t *testing.T) {
	exttest.Run(t, NewJava(), "A.java", []exttest.Case{
		{Name: "comments", None: true, Src: "class A {\n  // RestTemplate t = new RestTemplate(); System.getenv(\"X\");\n  /* @GetMapping(\"/x\") DriverManager.getConnection(\"jdbc:postgresql://db/x\") */\n  /** ManagedChannelBuilder.forAddress(\"a\", 1).usePlaintext() */\n}"},
		{Name: "strings", None: true, Src: "class A { String s = \"System.getenv(\\\"X\\\") new RestTemplate() usePlaintext()\"; String u = \"@GetMapping(/x)\"; }"},
		{Name: "unrelated get", Src: "import java.util.Map;\nclass A { void f(Map<String, String> m) { m.get(\"/healthz\"); } }", Not: []string{"endpoint/*"}},
		{Name: "unrelated Retry name", Src: "class Retry {}\nclass A { @Retry void f() {} }", Not: []string{"resilience/*"}},
	})
	exttest.Run(t, NewKotlin(), "A.kt", []exttest.Case{
		{Name: "comments", None: true, Src: "// System.getenv(\"X\")\n/* get(\"/healthz\") { } */\nfun f() = 1\n"},
		{Name: "strings", None: true, Src: "val s = \"System.getenv(\\\"X\\\") RestTemplate()\"\n"},
		{Name: "get without ktor", Src: "fun f(m: Map<String, Int>) = m.get(\"/x\")\n", Not: []string{"endpoint/*"}},
	})
	exttest.Run(t, NewConfig(), "application.properties", []exttest.Case{
		{Name: "comments", None: true, Src: "# server.port=8080\n! spring.kafka.bootstrap-servers=k:9092\n"},
	})
}
