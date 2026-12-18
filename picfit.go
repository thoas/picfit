package picfit

import (
	"context"
	"fmt"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"path/filepath"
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

	for _, format := range cfg.Engine.AutoFormats {
		if _, ok := engine.ContentTypes[format]; !ok {
			return nil, fmt.Errorf("engine.auto_formats: unknown format %q", format)
		}
	}

	sourceStorage, destinationStorage, destinationReadOnlyStorage, err := storage.New(ctx,
		log.With(slog.String("logger", "storage")), cfg.Storage)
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
	clientOptions := []httppkg.ClientOption{
		httppkg.WithUserAgent(cfg.Options.DefaultUserAgent),
		httppkg.WithFetchPolicy(policy),
	}
	if cfg.Options.SourceTimeout > 0 {
		clientOptions = append(clientOptions, httppkg.WithClientTimeout(time.Duration(cfg.Options.SourceTimeout)*time.Second))
	}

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
	if cfg.Options.MaxProcessorConcurrent != nil {
		processor.withSemaphore = true
		processor.semaphore = make(chan struct{}, *cfg.Options.MaxProcessorConcurrent)
		processor.semaphoreOperations = cfg.Options.MaxProcessorConcurrentOperations
	}
	if cfg.Options.MaxImageDimensions != nil {
		processor.maxImageDimensions = cfg.Options.MaxImageDimensions
	}
	if cfg.Options.MaxImagePixels > 0 {
		processor.maxImagePixels = cfg.Options.MaxImagePixels
	}
	processor.maxSourceFileSize = cfg.Options.MaxSourceFileSize
	processor.maxAnimationFrames = cfg.Options.MaxAnimationFrames
	if fallback := cfg.Options.FallbackImage; fallback != nil && fallback.Path != "" {
		if _, ok := image.Extensions[mime.TypeByExtension(filepath.Ext(fallback.Path))]; !ok {
			return nil, fmt.Errorf("options.fallback_image: unsupported image format %q", filepath.Ext(fallback.Path))
		}
		data, err := os.ReadFile(fallback.Path)
		if err != nil {
			return nil, fmt.Errorf("options.fallback_image: %w", err)
		}
		processor.fallbackImage = data
		processor.fallbackName = filepath.Base(fallback.Path)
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
