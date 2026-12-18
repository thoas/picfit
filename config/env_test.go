package config

import (
	"testing"

	"github.com/spf13/viper"
)

func TestEnvName(t *testing.T) {
	for key, name := range map[string]string{
		"secret_key":                  "PICFIT_SECRET_KEY",
		"storage.dst.location":        "PICFIT_STORAGE_DST_LOCATION",
		"kvstore.redis-cluster.addrs": "PICFIT_KVSTORE_REDIS_CLUSTER_ADDRS",
	} {
		if got := envName(key); got != name {
			t.Errorf("envName(%q) = %q, want %q", key, got, name)
		}
	}
}

func TestLoadFromEnv(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)

	t.Setenv("PICFIT_SECRET_KEY", "s3cr3t")
	t.Setenv("PICFIT_PORT", "3002")
	t.Setenv("PICFIT_ALLOWED_ORIGINS", "https://a.example.com,https://b.example.com")
	t.Setenv("PICFIT_OPTIONS_ENABLE_HEALTH", "true")
	t.Setenv("PICFIT_STORAGE_DST_TYPE", "s3")
	t.Setenv("PICFIT_STORAGE_DST_LOCATION", "picfit")
	t.Setenv("PICFIT_KVSTORE_CACHE_EXPIRATION", "60")

	cfg, err := LoadFromContent(`{
	  "secret_key": "from the file",
	  "storage": { "dst": { "type": "fs", "bucket_name": "images" } },
	  "options": { "transform_timeout": 5 }
	}`)
	if err != nil {
		t.Fatal(err)
	}
	// A variable set wins over the file, which gives the rest.
	if cfg.SecretKey != "s3cr3t" || cfg.Port != 3002 {
		t.Fatalf("secret_key %q, port %d", cfg.SecretKey, cfg.Port)
	}
	if len(cfg.AllowedOrigins) != 2 || cfg.AllowedOrigins[1] != "https://b.example.com" {
		t.Fatalf("allowed_origins = %#v", cfg.AllowedOrigins)
	}
	if !cfg.Options.EnableHealth || cfg.Options.TransformTimeout != 5 {
		t.Fatalf("options = %#v", cfg.Options)
	}
	dst := cfg.Storage.Destination
	if dst.Type != "s3" || dst.Location != "picfit" || dst.BucketName != "images" {
		t.Fatalf("storage.dst = %#v", dst)
	}
	// Unset, a section stays as the file leaves it.
	if cfg.Storage.Source != nil {
		t.Fatalf("storage.src = %#v", cfg.Storage.Source)
	}
	if cfg.KVStore.Cache.Expiration != 60 {
		t.Fatalf("kvstore.cache.expiration = %d", cfg.KVStore.Cache.Expiration)
	}
}

func TestLoadWithoutFile(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)

	t.Setenv("PICFIT_SECRET_KEY", "s3cr3t")
	t.Setenv("PICFIT_STORAGE_SRC_TYPE", "fs")
	t.Setenv("PICFIT_STORAGE_SRC_LOCATION", "/data")

	cfg, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.SecretKey != "s3cr3t" || cfg.Port != DefaultPort {
		t.Fatalf("secret_key %q, port %d", cfg.SecretKey, cfg.Port)
	}
	if cfg.Storage == nil || cfg.Storage.Source.Location != "/data" || cfg.Storage.Destination != nil {
		t.Fatalf("storage = %#v", cfg.Storage)
	}
	if cfg.Options == nil || cfg.Options.TransformTimeout != DefaultTransformTimeout {
		t.Fatalf("options = %#v", cfg.Options)
	}
}
