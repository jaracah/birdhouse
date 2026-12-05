package api

import (
	"encoding/json"
	"testing"
)

func TestProdConfigEnvOverrides(t *testing.T) {
	t.Setenv("DB_HOST", "ep-example.us-east-2.aws.neon.tech")
	t.Setenv("DB_USER", "birdhouse_app")
	t.Setenv("STORAGE_BUCKET", "example-uploads")
	t.Setenv("PORT", "9999")
	t.Setenv("DB_SSL_MODE", "verify-full")

	cfg, err := LoadConfig("../../config/config.prod.json")
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	var db map[string]any
	if err := json.Unmarshal(cfg.Database.Options, &db); err != nil {
		t.Fatalf("db options: %v", err)
	}
	if db["host"] != "ep-example.us-east-2.aws.neon.tech" || db["user"] != "birdhouse_app" {
		t.Errorf("db host/user not overridden: %v", db)
	}
	if db["ssl_mode"] != "verify-full" {
		t.Errorf("ssl_mode not overridden: %v", db["ssl_mode"])
	}
	if db["name"] != "birdhouse" || db["port"] != "5432" {
		t.Errorf("file values lost: %v", db)
	}
	if cfg.Storage.Options["bucket"] != "example-uploads" {
		t.Errorf("bucket = %q", cfg.Storage.Options["bucket"])
	}
	if cfg.Server.Port != "9999" {
		t.Errorf("port = %q", cfg.Server.Port)
	}
	if cfg.MQTT != nil {
		t.Errorf("prod config must not configure mqtt (Cloud Run scales to zero)")
	}
}
