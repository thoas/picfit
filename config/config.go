package config

import (
	"bytes"
	"fmt"

	"github.com/spf13/viper"
	"github.com/thoas/picfit/engine"

	"github.com/thoas/picfit/constants"
	engineconfig "github.com/thoas/picfit/engine/config"
	"github.com/thoas/picfit/logger"
	"github.com/thoas/picfit/storage"
	"github.com/thoas/picfit/store"
)

// Shard is a struct to allow shard location when files are uploaded
type Shard struct {
	Depth    int
	RestOnly bool
	Width    int
}

// AllowedSize is a struct used in the allowed_sizes option
type AllowedSize struct {
	Height int
	Width  int
}

// Options is a struct to add options to the application
type Options struct {
	AllowedIPAddresses []string `mapstructure:"allowed_ip_addresses"`
	// TrustedProxies are the addresses or CIDR ranges of the reverse proxies whose X-Forwarded-For
	// and X-Real-IP headers give the client IP address. Without them the headers are ignored:
	// any client could send them to pass allowed_ip_addresses.
	TrustedProxies       []string      `mapstructure:"trusted_proxies"`
	AllowedSizes         []AllowedSize `mapstructure:"allowed_sizes"`
	AllowedSourceHosts   []string      `mapstructure:"allowed_source_hosts"`
	BlockPrivateNetworks bool          `mapstructure:"block_private_networks"`
	DefaultUserAgent     string        `mapstructure:"default_user_agent"`
	EnableCascadeDelete  bool          `mapstructure:"enable_cascade_delete"`
	EnableDelete         bool          `mapstructure:"enable_delete"`
	EnableHealth         bool          `mapstructure:"enable_health"`
	EnablePprof          bool          `mapstructure:"enable_pprof"`
	EnableStats          bool          `mapstructure:"enable_stats"`
	EnableUpload         bool          `mapstructure:"enable_upload"`
	// EnableDisplayBody accepts POST /display, its source sent in the request's body
	// instead of being read from the source storage or a url.
	EnableDisplayBody bool   `mapstructure:"enable_display_body"`
	EnablePrometheus  bool   `mapstructure:"enable_prometheus"`
	MimetypeDetector  string `mapstructure:"mimetype_detector"`
	TransformTimeout  int    `mapstructure:"transform_timeout"`
	// FreeMemoryInterval is the interval in seconds between the returns of the memory freed by libvips
	// to the system, DefaultFreeMemoryInterval when nil, 0 disables them.
	FreeMemoryInterval               *int               `mapstructure:"free_memory_interval"`
	MaxProcessorConcurrent           *int               `mapstructure:"max_processor_concurrent"`
	MaxProcessorConcurrentOperations []engine.Operation `mapstructure:"max_processor_concurrent_operations"`
	MaxImageDimensions               *AllowedSize       `mapstructure:"max_image_dimensions"`
	MaxImagePixels                   int64              `mapstructure:"max_image_pixels"`
	// MaxSourceFileSize is the maximum size in bytes of a source image, 0 for no limit.
	MaxSourceFileSize int64 `mapstructure:"max_source_file_size"`
	// MaxAnimationFrames is the maximum number of frames of an animated source, 0 for no limit.
	MaxAnimationFrames int `mapstructure:"max_animation_frames"`
	// SourceTimeout is the timeout in seconds to download a source from its url, 10 by default.
	SourceTimeout int `mapstructure:"source_timeout"`
	// Presets are named sets of parameters in query string form, applied with the preset parameter.
	Presets map[string]string `mapstructure:"presets"`
	// EnableClientHints reads the DPR and Width client hints when the request has no dpr or size.
	EnableClientHints bool `mapstructure:"enable_client_hints"`
	// FallbackImage is displayed instead of a source that cannot be retrieved.
	FallbackImage *FallbackImage `mapstructure:"fallback_image"`
	// OnlyPresets refuses the requests whose parameters do not come from presets.
	OnlyPresets bool `mapstructure:"only_presets"`
	// CacheControl is the Cache-Control header of the images displayed, "must-revalidate" by default.
	CacheControl string `mapstructure:"cache_control"`
	// SignatureAlgorithms are the accepted signature algorithms (sha1, sha256), all by default.
	SignatureAlgorithms []string `mapstructure:"signature_algorithms"`
	// EnableInfo enables the /info endpoint, which returns the dimensions and format of a source.
	EnableInfo bool `mapstructure:"enable_info"`
	// ReadHeaderTimeout is the timeout in seconds to read the headers of a request,
	// DefaultReadHeaderTimeout when nil, 0 to fall back on ReadTimeout.
	ReadHeaderTimeout *int `mapstructure:"read_header_timeout"`
	// ReadTimeout is the timeout in seconds to read a request, its body included,
	// DefaultReadTimeout when nil, 0 for no limit.
	ReadTimeout *int `mapstructure:"read_timeout"`
	// IdleTimeout is the time in seconds an idle keep-alive connection stays open,
	// DefaultIdleTimeout when nil, 0 to fall back on ReadTimeout.
	IdleTimeout *int `mapstructure:"idle_timeout"`
	// ShutdownTimeout is the time in seconds left at shutdown to the requests and to the images
	// being stored, DefaultShutdownTimeout when nil, 0 to stop at once.
	ShutdownTimeout *int `mapstructure:"shutdown_timeout"`
}

// FallbackImage is an image displayed when the source cannot be retrieved
type FallbackImage struct {
	// Path of the image on the local filesystem.
	Path string
	// URL of the image, downloaded at startup, when Path is empty.
	URL string
	// StatusCode of the response, 200 by default.
	StatusCode int `mapstructure:"status_code"`
}

// Sentry is a struct to configure sentry using a dsn
type Sentry struct {
	DSN  string
	Tags map[string]string
}

// Config is a struct to load configuration flags
type Config struct {
	AllowedHeaders []string `mapstructure:"allowed_headers"`
	AllowedMethods []string `mapstructure:"allowed_methods"`
	AllowedOrigins []string `mapstructure:"allowed_origins"`
	Debug          bool
	Engine         *engineconfig.Config
	KVStore        *store.Config
	Logger         logger.Config
	Options        *Options
	Port           int
	SecretKey      string `mapstructure:"secret_key"`
	Sentry         *Sentry
	Shard          *Shard
	Storage        *storage.Config
}

// DefaultConfig returns a default config instance
func DefaultConfig() *Config {
	return &Config{
		Engine: &engineconfig.Config{
			DefaultFormat: DefaultFormat,
			Format:        "",
			Quality:       DefaultQuality,
		},
		Options: &Options{
			DefaultUserAgent: fmt.Sprint(DefaultUserAgent, "/", constants.Version),
			EnableDelete:     false,
			EnableUpload:     false,
			MimetypeDetector: DefaultMimetypeDetector,
			TransformTimeout: DefaultTransformTimeout,
		},
		Port: DefaultPort,
		KVStore: &store.Config{
			Type: "dummy",
		},
		Shard: &Shard{
			Depth:    DefaultShardDepth,
			RestOnly: DefaultShardRestOnly,
			Width:    DefaultShardWidth,
		},
	}
}

func load(content string, isPath bool) (*Config, error) {
	config := &Config{}

	defaultConfig := DefaultConfig()

	viper.SetDefault("options", defaultConfig.Options)
	viper.SetDefault("shard", defaultConfig.Shard)
	viper.SetDefault("port", defaultConfig.Port)
	viper.SetDefault("kvstore", defaultConfig.KVStore)
	viper.SetDefault("engine", defaultConfig.Engine)
	viper.SetEnvPrefix("picfit")

	var err error

	if isPath == true {
		viper.SetConfigFile(content)
		err = viper.ReadInConfig()
		if err != nil {
			return nil, err
		}
	} else {
		viper.SetConfigType("json")

		err = viper.ReadConfig(bytes.NewBuffer([]byte(content)))

		if err != nil {
			return nil, err
		}
	}

	if err = viper.Unmarshal(&config); err != nil {
		return nil, err
	}

	if err = fromEnv(config); err != nil {
		return nil, err
	}

	if config.Options.TransformTimeout == 0 {
		config.Options.TransformTimeout = DefaultTransformTimeout
	}

	return config, nil
}

// Load creates a Config struct from a config file path, and the
// environment variables (see fromEnv). Without a path, from those alone.
func Load(path string) (*Config, error) {
	if path == "" {
		return load("{}", false)
	}
	return load(path, true)
}

// LoadFromContent creates a Config struct from a config content, and the
// environment variables (see fromEnv)
func LoadFromContent(content string) (*Config, error) {
	return load(content, false)
}
