package config

import (
	"fmt"
	"net"
	"time"

	"github.com/caarlos0/env/v11"
)

type Env string

const (
	EnvDevelopment Env = "development"
	EnvStaging     Env = "staging"
	EnvProduction  Env = "production"
)

type Config struct {
	Env         Env    `env:"APP_ENV" envDefault:"development"`
	HTTPAddr    string `env:"HTTP_ADDR" envDefault:":8080"`
	DatabaseURL string `env:"DATABASE_URL,required,notEmpty"`
	// DBMaxConns sizes the connection pool. pgx's own default is one per CPU, which on a 4-vCPU server is
	// 4, and River keeps one of those for job notifications.
	DBMaxConns      int32             `env:"DB_MAX_CONNS" envDefault:"20"`
	DevUserEmail    string            `env:"DEV_USER_EMAIL" envDefault:"dev@example.test"`
	MigrateOnStart  bool              `env:"MIGRATE_ON_START" envDefault:"true"`
	AnthropicAPIKey string            `env:"ANTHROPIC_API_KEY"`
	LLMModel        string            `env:"LLM_MODEL" envDefault:"claude-sonnet-5-5"`
	LLMRouteModels  map[string]string `env:"LLM_ROUTE_MODELS"`
	LLMTimeout      time.Duration     `env:"LLM_TIMEOUT" envDefault:"10m"`
	LLMMaxRetries   int               `env:"LLM_MAX_RETRIES" envDefault:"2"`
	// LLMBaseURL sends Claude calls somewhere other than Anthropic's API: a gateway, or a local fake for load tests.
	LLMBaseURL string `env:"LLM_BASE_URL"`
	// DebugAddr serves profiles and runtime statistics; it must be a loopback address.
	DebugAddr     string `env:"DEBUG_ADDR"`
	StorageDriver string `env:"STORAGE_DRIVER" envDefault:"dir"`
	StorageDir    string `env:"STORAGE_DIR" envDefault:"data/blobs"`
	S3Endpoint    string `env:"S3_ENDPOINT"`
	S3Region      string `env:"S3_REGION"`
	S3Bucket      string `env:"S3_BUCKET"`
	S3AccessKey   string `env:"S3_ACCESS_KEY"`
	S3SecretKey   string `env:"S3_SECRET_KEY"`
	// RunJobs makes serve also work background jobs; turn it off when a separate worker runs them.
	RunJobs        bool `env:"RUN_JOBS" envDefault:"true"`
	JobConcurrency int  `env:"JOB_CONCURRENCY" envDefault:"4"`
}

func Load() (Config, error) {
	cfg, err := env.ParseAs[Config]()
	if err != nil {
		return Config{}, fmt.Errorf("load config: %w", err)
	}
	switch cfg.Env {
	case EnvDevelopment:
	case EnvStaging, EnvProduction:
		if cfg.AnthropicAPIKey == "" {
			return Config{}, fmt.Errorf("load config: ANTHROPIC_API_KEY is required in %s", cfg.Env)
		}
		// Container disks are replaced on every deploy, so files must live in object storage.
		if cfg.StorageDriver != "s3" {
			return Config{}, fmt.Errorf("load config: STORAGE_DRIVER must be s3 in %s", cfg.Env)
		}
	default:
		return Config{}, fmt.Errorf("load config: unknown APP_ENV %q", cfg.Env)
	}
	if cfg.DebugAddr != "" {
		host, _, err := net.SplitHostPort(cfg.DebugAddr)
		if ip := net.ParseIP(host); err != nil || (host != "localhost" && (ip == nil || !ip.IsLoopback())) {
			return Config{}, fmt.Errorf("load config: DEBUG_ADDR must be a loopback address such as localhost:6060")
		}
	}
	if cfg.DBMaxConns < 4 || cfg.DBMaxConns > 200 {
		return Config{}, fmt.Errorf("load config: DB_MAX_CONNS must be between 4 and 200")
	}
	if cfg.JobConcurrency < 1 || cfg.JobConcurrency > 50 {
		return Config{}, fmt.Errorf("load config: JOB_CONCURRENCY must be between 1 and 50")
	}
	if cfg.LLMMaxRetries < 0 || cfg.LLMMaxRetries > 5 {
		return Config{}, fmt.Errorf("load config: LLM_MAX_RETRIES must be between 0 and 5")
	}
	switch cfg.StorageDriver {
	case "dir":
	case "s3":
		if cfg.S3Endpoint == "" || cfg.S3Bucket == "" || cfg.S3AccessKey == "" || cfg.S3SecretKey == "" {
			return Config{}, fmt.Errorf("load config: STORAGE_DRIVER=s3 needs S3_ENDPOINT, S3_BUCKET, S3_ACCESS_KEY and S3_SECRET_KEY")
		}
	default:
		return Config{}, fmt.Errorf("load config: unknown STORAGE_DRIVER %q", cfg.StorageDriver)
	}
	return cfg, nil
}
