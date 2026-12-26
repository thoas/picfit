package config

import (
	"reflect"
	"strings"
	"testing"

	"github.com/spf13/viper"

	"github.com/thoas/picfit/engine"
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
	t.Setenv("PICFIT_OPTIONS_ALLOWED_SIZES", `[{"width": 100, "height": 50}, {"width": 400}]`)
	t.Setenv("PICFIT_OPTIONS_MAX_IMAGE_DIMENSIONS_WIDTH", "8000")
	t.Setenv("PICFIT_SENTRY_DSN", "https://key@sentry.example.com/1")
	t.Setenv("PICFIT_SENTRY_TAGS", `{"env": "production"}`)
	t.Setenv("PICFIT_ENGINE_FACE_DETECTION_ENABLED", "true")
	t.Setenv("PICFIT_ENGINE_FACE_DETECTION_MIN_SCORE", "7.5")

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
	// Lists of objects and maps, in JSON.
	sizes := cfg.Options.AllowedSizes
	if len(sizes) != 2 || sizes[0] != (AllowedSize{Width: 100, Height: 50}) || sizes[1].Width != 400 {
		t.Fatalf("options.allowed_sizes = %#v", sizes)
	}
	if cfg.Options.MaxImageDimensions == nil || cfg.Options.MaxImageDimensions.Width != 8000 {
		t.Fatalf("options.max_image_dimensions = %#v", cfg.Options.MaxImageDimensions)
	}
	if cfg.Sentry == nil || cfg.Sentry.DSN != "https://key@sentry.example.com/1" ||
		cfg.Sentry.Tags["env"] != "production" {
		t.Fatalf("sentry = %#v", cfg.Sentry)
	}
	if !cfg.Engine.FaceDetectionEnabled() || cfg.Engine.FaceDetection.MinScore != 7.5 {
		t.Fatalf("engine.face_detection = %#v", cfg.Engine.FaceDetection)
	}
}

func TestLoadFromEnvInvalidJSON(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)

	t.Setenv("PICFIT_OPTIONS_ALLOWED_SIZES", "100x100")
	if _, err := LoadFromContent(`{}`); err == nil ||
		!strings.Contains(err.Error(), "PICFIT_OPTIONS_ALLOWED_SIZES") {
		t.Fatalf("error = %v", err)
	}
}

// Every setting has its variable: a new field of Config needs no change here.
func TestEveryKeyHasAVariable(t *testing.T) {
	paths := map[string]bool{}
	for _, key := range envKeys(reflect.TypeOf(Config{}), "") {
		paths[key.path] = true
	}
	for _, path := range []string{
		"allowed_headers", "debug", "port", "secret_key",
		"engine.backends.vips.concurrency", "engine.jpeg_quality", "engine.avif_effort", "engine.webp_effort",
		"kvstore.prefix", "kvstore.redis.host", "kvstore.redis-roundrobin.addrs",
		"logger.level", "options.allowed_sizes", "options.max_processor_concurrent_operations",
		"sentry.dsn", "sentry.tags", "shard.restonly",
		"storage.src.access_key_id", "storage.dst-ro.location",
	} {
		if !paths[path] {
			t.Errorf("no variable for %s", path)
		}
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

func TestLoadEffortsFromEnv(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)

	// 0 is a valid effort, it is told apart from an unset one
	t.Setenv("PICFIT_ENGINE_AVIF_EFFORT", "0")
	t.Setenv("PICFIT_ENGINE_PNG_COMPRESSION", "9")

	cfg, err := LoadFromContent(`{"engine": {"webp_quality": 70}}`)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Engine.AvifEffort == nil || *cfg.Engine.AvifEffort != 0 {
		t.Fatalf("avif_effort = %v", cfg.Engine.AvifEffort)
	}
	if cfg.Engine.WebpEffort != nil {
		t.Fatalf("webp_effort = %v, want unset", *cfg.Engine.WebpEffort)
	}
	if cfg.Engine.PngCompression != 9 || cfg.Engine.WebpQuality != 70 {
		t.Fatalf("engine = %#v", cfg.Engine)
	}
}

func TestLoadFastJpegShrink(t *testing.T) {
	for name, tc := range map[string]struct {
		content string
		env     string
		want    bool
	}{
		"default":    {content: `{"engine": {"backends": {"vips": {"weight": 1}}}}`, want: true},
		"json false": {content: `{"engine": {"backends": {"vips": {"fast_jpeg_shrink": false}}}}`, want: false},
		"env false":  {content: `{"engine": {"backends": {"vips": {"weight": 1}}}}`, env: "false", want: false},
		"json true":  {content: `{"engine": {"backends": {"vips": {"fast_jpeg_shrink": true}}}}`, want: true},
	} {
		t.Run(name, func(t *testing.T) {
			viper.Reset()
			t.Cleanup(viper.Reset)
			if tc.env != "" {
				t.Setenv("PICFIT_ENGINE_BACKENDS_VIPS_FAST_JPEG_SHRINK", tc.env)
			}
			cfg, err := LoadFromContent(tc.content)
			if err != nil {
				t.Fatal(err)
			}
			if got := cfg.Engine.Backends.Vips.FastJpegShrinkEnabled(); got != tc.want {
				t.Fatalf("fast_jpeg_shrink = %v, want %v", got, tc.want)
			}
		})
	}
}

// A comma-separated variable also fills the lists whose elements are of a type
// of their own, not only the []string ones.
func TestLoadOperationsFromEnv(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)

	t.Setenv("PICFIT_OPTIONS_MAX_PROCESSOR_CONCURRENT_OPERATIONS", "resize,thumbnail")

	cfg, err := LoadFromContent(`{}`)
	if err != nil {
		t.Fatal(err)
	}
	want := []engine.Operation{engine.Resize, engine.Thumbnail}
	if got := cfg.Options.MaxProcessorConcurrentOperations; !reflect.DeepEqual(got, want) {
		t.Fatalf("options.max_processor_concurrent_operations = %#v, want %#v", got, want)
	}
}
