package picfit

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/thoas/picfit/constants"

	"github.com/thoas/picfit/config"
	"github.com/thoas/picfit/engine"
	"github.com/thoas/picfit/engine/backend"
	httppkg "github.com/thoas/picfit/http"
	"github.com/thoas/picfit/image"
	"github.com/thoas/picfit/logger"
	"github.com/thoas/picfit/storage"
	"github.com/thoas/picfit/store"
)

// NewProcessor returns a Processor instance from a config.Config instance
func NewProcessor(ctx context.Context, cfg *config.Config) (*Processor, error) {
	cfg.Logger.ContextKeys = []string{constants.RequestIDCtx}
	log := logger.New(cfg.Logger)

	if cfg.Engine.Backends != nil && cfg.Engine.Backends.Vips != nil {
		if err := backend.ValidVipsFormats(cfg.Engine.Backends.Vips.UntrustedFormats); err != nil {
			return nil, fmt.Errorf("engine.backends.vips.untrusted_formats: %w", err)
		}
	}

	if err := cfg.Engine.Validate(); err != nil {
		return nil, err
	}

	freeMemoryInterval := config.DefaultFreeMemoryInterval
	if interval := cfg.Options.FreeMemoryInterval; interval != nil {
		if *interval < 0 {
			return nil, fmt.Errorf("options.free_memory_interval: %d is negative", *interval)
		}
		freeMemoryInterval = *interval
	}
	backend.StartMemoryTrimmer(time.Duration(freeMemoryInterval) * time.Second)

	if limit := cfg.Options.MaxProcessorConcurrent; limit != nil && *limit < 0 {
		return nil, fmt.Errorf("options.max_processor_concurrent: %d is negative", *limit)
	}

	for _, format := range cfg.Engine.AutoFormats {
		if _, ok := engine.ContentTypes[format]; !ok {
			return nil, fmt.Errorf("engine.auto_formats: unknown format %q", format)
		}
	}

	storageClientOptions := []httppkg.ClientOption{httppkg.WithUserAgent(cfg.Options.DefaultUserAgent)}
	if cfg.Options.SourceTimeout > 0 {
		storageClientOptions = append(storageClientOptions, httppkg.WithClientTimeout(time.Duration(cfg.Options.SourceTimeout)*time.Second))
	}
	// base_url comes from the configuration: the fetch policy of the user urls does not apply to the storages
	sourceStorage, destinationStorage, destinationReadOnlyStorage, err := storage.New(ctx,
		log.With(slog.String("logger", "storage")), cfg.Storage, storageClientOptions...)
	if err != nil {
		return nil, err
	}

	s, err := store.New(ctx,
		log.With(slog.String("logger", "store")),
		cfg.KVStore)
	if err != nil {
		return nil, err
	}

	e := engine.New(*cfg.Engine, log.With(slog.String("logger", "engine")))

	log.InfoContext(ctx, "Image engine configured",
		slog.String("engine", e.String()))

	policy := httppkg.NewFetchPolicy(cfg.Options.BlockPrivateNetworks, cfg.Options.AllowedSourceHosts)
	clientOptions := append(storageClientOptions, httppkg.WithFetchPolicy(policy))

	processor := &Processor{
		Logger: log,

		config:                     cfg,
		destinationStorage:         destinationStorage,
		destinationReadOnlyStorage: destinationReadOnlyStorage,
		engine:                     e,
		sourceStorage:              sourceStorage,
		store:                      s,
		urlPolicy:                  policy,
		urlClient:                  httppkg.NewClient(clientOptions...),
	}
	limit := maxProcessorConcurrent(cfg.Options)
	defaultMetrics.limit.Set(float64(limit))
	if limit > 0 {
		processor.withSemaphore = true
		processor.semaphore = make(chan struct{}, limit)
		processor.semaphoreOperations = cfg.Options.MaxProcessorConcurrentOperations
		if len(processor.semaphoreOperations) == 0 {
			processor.semaphoreOperations = limitedOperations
		}
		log.InfoContext(ctx, "Concurrency limiter configured",
			slog.Int("max-processor-concurrent", limit),
			slog.Any("operations", processor.semaphoreOperations))
	}
	if cfg.Options.MaxImageDimensions != nil {
		processor.maxImageDimensions = cfg.Options.MaxImageDimensions
	}
	if cfg.Options.MaxImagePixels > 0 {
		processor.maxImagePixels = cfg.Options.MaxImagePixels
	}
	if cfg.Engine.FaceDetectionEnabled() {
		processor.faceMinScore = cfg.Engine.FaceDetection.MinScore
		if processor.faceMinScore == 0 {
			processor.faceMinScore = backend.DefaultFaceMinScore
		}
	}
	processor.maxSourceFileSize = cfg.Options.MaxSourceFileSize
	processor.maxAnimationFrames = cfg.Options.MaxAnimationFrames
	if fallback := cfg.Options.FallbackImage; fallback != nil && (fallback.Path != "" || fallback.URL != "") {
		data, name, err := loadFallbackImage(ctx, fallback, cfg.Options.DefaultUserAgent)
		if err != nil {
			return nil, fmt.Errorf("options.fallback_image: %w", err)
		}
		processor.fallbackImage = data
		processor.fallbackName = name
		processor.fallbackStatus = fallback.StatusCode
		if processor.fallbackStatus == 0 {
			processor.fallbackStatus = http.StatusOK
		}
		if processor.fallbackStatus < 200 || processor.fallbackStatus > 599 {
			return nil, fmt.Errorf("options.fallback_image.status_code: invalid status code %d", fallback.StatusCode)
		}
	}
	return processor, nil
}

// loadFallbackImage reads the fallback image from its path, or downloads it from its url.
// It returns the image and a file name whose extension gives its format.
func loadFallbackImage(ctx context.Context, fallback *config.FallbackImage, userAgent string) ([]byte, string, error) {
	if fallback.Path != "" {
		name := filepath.Base(fallback.Path)
		if _, ok := image.Extensions[mime.TypeByExtension(filepath.Ext(name))]; !ok {
			return nil, "", fmt.Errorf("unsupported image format %q", filepath.Ext(name))
		}
		data, err := os.ReadFile(fallback.Path)
		return data, name, err
	}

	u, err := url.Parse(fallback.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, "", fmt.Errorf("invalid url %q", fallback.URL)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, "", err
	}
	// the url comes from the configuration: the fetch policy of the user urls does not apply
	resp, err := httppkg.NewClient(httppkg.WithUserAgent(userAgent)).Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("%s returned status %d", fallback.URL, resp.StatusCode)
	}

	// the format comes from the Content-Type, or else from the extension of the url
	contentType, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	extension, ok := image.Extensions[contentType]
	if !ok {
		extension, ok = image.Extensions[mime.TypeByExtension(filepath.Ext(u.Path))]
	}
	if !ok {
		return nil, "", fmt.Errorf("unsupported image format %q", resp.Header.Get("Content-Type"))
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxFallbackImageSize+1))
	if err != nil {
		return nil, "", err
	}
	if len(data) > maxFallbackImageSize {
		return nil, "", fmt.Errorf("image is larger than %d bytes", maxFallbackImageSize)
	}
	return data, "fallback." + extension, nil
}

// maxFallbackImageSize is the maximum size of a fallback image downloaded at startup.
const maxFallbackImageSize = 20 << 20

// limitedOperations are the operations the concurrency limiter applies to by default: those which transform the image.
var limitedOperations = []engine.Operation{
	engine.Effect, engine.Fit, engine.Flat, engine.Flip, engine.Resize, engine.Rotate, engine.Thumbnail,
}

// maxProcessorConcurrent is the number of transformations running at the same time:
// the CPUs available by default, 0 for no limit.
func maxProcessorConcurrent(options *config.Options) int {
	if options.MaxProcessorConcurrent == nil {
		return runtime.GOMAXPROCS(0)
	}
	return *options.MaxProcessorConcurrent
}
