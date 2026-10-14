package config_test

import (
	"testing"

	"studioos/platform/internal/config"
)

func TestLoad(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		wantErr bool
	}{
		{"development runs without a key", map[string]string{"APP_ENV": "development"}, false},
		{"production refuses to start without a key", map[string]string{"APP_ENV": "production"}, true},
		{"staging refuses to start without a key", map[string]string{"APP_ENV": "staging"}, true},
		{"production on local disk", map[string]string{"APP_ENV": "production", "ANTHROPIC_API_KEY": "sk-test"}, true},
		{"production with object storage", map[string]string{
			"APP_ENV": "production", "ANTHROPIC_API_KEY": "sk-test", "STORAGE_DRIVER": "s3",
			"S3_ENDPOINT": "fsn1.your-objectstorage.com", "S3_BUCKET": "studioos", "S3_ACCESS_KEY": "a", "S3_SECRET_KEY": "b",
		}, false},
		{"object storage without credentials", map[string]string{"STORAGE_DRIVER": "s3", "S3_ENDPOINT": "x", "S3_BUCKET": "y"}, true},
		{"unknown storage", map[string]string{"STORAGE_DRIVER": "ftp"}, true},
		{"unknown environment", map[string]string{"APP_ENV": "prod"}, true},
		{"too many retries", map[string]string{"LLM_MAX_RETRIES": "9"}, true},
		{"debug endpoints on loopback", map[string]string{"DEBUG_ADDR": "127.0.0.1:6060"}, false},
		{"debug endpoints on localhost", map[string]string{"DEBUG_ADDR": "localhost:6060"}, false},
		{"debug endpoints on every interface", map[string]string{"DEBUG_ADDR": ":6060"}, true},
		{"debug endpoints on a public address", map[string]string{"DEBUG_ADDR": "203.0.113.5:6060"}, true},
		{"no jobs at all", map[string]string{"JOB_CONCURRENCY": "0"}, true},
		{"a pool too small for River and requests", map[string]string{"DB_MAX_CONNS": "2"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("DATABASE_URL", "postgres://localhost/test")
			t.Setenv("APP_ENV", "development")
			t.Setenv("ANTHROPIC_API_KEY", "")
			t.Setenv("LLM_MAX_RETRIES", "2")
			t.Setenv("DEBUG_ADDR", "")
			t.Setenv("JOB_CONCURRENCY", "4")
			t.Setenv("DB_MAX_CONNS", "20")
			for _, k := range []string{"STORAGE_DRIVER", "S3_ENDPOINT", "S3_BUCKET", "S3_ACCESS_KEY", "S3_SECRET_KEY"} {
				t.Setenv(k, "")
			}
			t.Setenv("STORAGE_DRIVER", "dir")
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			cfg, err := config.Load()
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if err == nil && cfg.LLMModel != "claude-sonnet-5-5" {
				t.Errorf("default model = %q", cfg.LLMModel)
			}
		})
	}
}

func TestRouteModelsFormat(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/test")
	t.Setenv("APP_ENV", "development")
	t.Setenv("LLM_ROUTE_MODELS", "kb.answer:claude-opus-5-5,brief.extract:claude-sonnet-5-5")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.LLMRouteModels["kb.answer"] != "claude-opus-5-5" || cfg.LLMRouteModels["brief.extract"] != "claude-sonnet-5-5" {
		t.Errorf("route models = %v", cfg.LLMRouteModels)
	}
}
