package engine

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"os/exec"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/pkg/errors"
	"github.com/thoas/picfit/engine/backend"
	"github.com/thoas/picfit/engine/config"
	"github.com/thoas/picfit/image"
)

type Engine struct {
	DefaultFormat  string
	DefaultQuality int
	Format         string
	backends       []*backendWrapper
	jpegQuality    int
	logger         *slog.Logger
	webpQuality    int
}

type backendWrapper struct {
	backend   backend.Backend
	mimetypes []string
	weight    int
}

// New initializes an Engine
func New(cfg config.Config, logger *slog.Logger) *Engine {
	var b []*backendWrapper

	encoding := backend.DefaultEncoding()
	encoding.PngCompression = cfg.PngCompression
	if cfg.AvifEffort != nil {
		encoding.AvifEffort = *cfg.AvifEffort
	}
	if cfg.WebpEffort != nil {
		encoding.WebpEffort = *cfg.WebpEffort
	}

	if cfg.Backends == nil {
		b = append(b, &backendWrapper{
			backend:   &backend.GoImage{Encoding: &encoding},
			mimetypes: MimeTypes,
		})
	} else {
		if cfg.Backends.Gifsicle != nil {
			path := cfg.Backends.Gifsicle.Path
			if path == "" {
				path = "gifsicle"
			}

			if _, err := exec.LookPath(path); err == nil {
				b = append(b, &backendWrapper{
					backend:   &backend.Gifsicle{Path: path},
					mimetypes: cfg.Backends.Gifsicle.Mimetypes,
					weight:    cfg.Backends.Gifsicle.Weight,
				})
			}
		}
		if cfg.Backends.GoImage != nil {
			b = append(b, &backendWrapper{
				backend:   &backend.GoImage{Encoding: &encoding},
				mimetypes: cfg.Backends.GoImage.Mimetypes,
				weight:    cfg.Backends.GoImage.Weight,
			})
		}
		if cfg.Backends.Vips != nil {
			vipsBackend := backend.NewVips(cfg.Backends.Vips.Concurrency, logger)
			vipsBackend.Encoding = &encoding
			vipsBackend.FastJpegShrink = cfg.Backends.Vips.FastJpegShrinkEnabled()
			if err := backend.AllowVipsFormats(cfg.Backends.Vips.UntrustedFormats); err != nil {
				logger.Error("vips formats not enabled", slog.Any("error", err))
			}
			b = append(b, &backendWrapper{
				backend:   vipsBackend,
				mimetypes: cfg.Backends.Vips.Mimetypes,
				weight:    cfg.Backends.Vips.Weight,
			})
		}
	}

	sort.Slice(b, func(i, j int) bool {
		return b[i].weight < b[j].weight
	})

	quality := config.DefaultQuality
	if cfg.Quality != 0 {
		quality = cfg.Quality
	}

	// an engine section in the config file replaces the default config
	defaultFormat := config.DefaultFormat
	if cfg.DefaultFormat != "" {
		defaultFormat = cfg.DefaultFormat
	}

	return &Engine{
		DefaultFormat:  defaultFormat,
		DefaultQuality: quality,
		Format:         cfg.Format,
		backends:       b,
		jpegQuality:    cfg.JpegQuality,
		logger:         logger,
		webpQuality:    cfg.WebpQuality,
	}
}

// Quality returns the default quality of the output format: jpeg_quality or webp_quality when set, quality otherwise.
func (e Engine) Quality(format string) int {
	switch {
	case (format == "jpg" || format == "jpeg") && e.jpegQuality > 0:
		return e.jpegQuality
	case format == "webp" && e.webpQuality > 0:
		return e.webpQuality
	}
	return e.DefaultQuality
}

func (e Engine) String() string {
	backendNames := []string{}
	for _, backend := range e.backends {
		backendNames = append(backendNames, backend.backend.String())
	}

	return strings.Join(backendNames, " ")
}

// Detects tells whether the first backend of the images of content type ct
// detects their interesting area (gravity smart and entropy): libvips only.
func (e Engine) Detects(ct string) bool {
	for _, b := range e.backends {
		if slices.Contains(b.mimetypes, ct) {
			_, ok := b.backend.(*backend.Vips)
			return ok
		}
	}
	return false
}

func (e Engine) Transform(ctx context.Context, dst io.Writer, output *image.ImageFile, operations []EngineOperation) (*image.ImageFile, error) {
	var (
		err    error
		source = output.Stream
	)

	ct := output.ContentType()
	for i := range operations {
		isLast := i == len(operations)-1
		var target io.Writer

		// swith writer target
		// on last operation we write on dst
		// else we use a temp buffer
		if isLast {
			target = dst
		} else {
			target = &bytes.Buffer{}
		}
		output.Stream = source

		handled := false
		for j := range e.backends {
			if !slices.Contains(e.backends[j].mimetypes, ct) {
				continue
			}

			start := time.Now()
			err = operate(ctx, target, e.backends[j].backend, output, operations[i].Operation, operations[i].Options)
			if err == nil {
				duration := time.Since(start)
				defaultMetrics.operationSeconds.WithLabelValues(
					operations[i].Operation.String(),
					e.backends[j].backend.String(),
					ct,
				).Observe(duration.Seconds())
				e.logger.InfoContext(ctx, "Engine handled image",
					slog.String("image", output.Filepath),
					slog.String("backend", e.backends[j].backend.String()),
					slog.String("operation", operations[i].Operation.String()),
					slog.String("options", operations[i].Options.String()),
					slog.Duration("duration", duration),
				)
				handled = true
				break
			}

			if !errors.Is(err, backend.MethodNotImplementedError) {
				return nil, err
			}
		}
		// otherwise the next operation would read an empty stream and the response would be empty
		if !handled {
			return nil, errors.Wrapf(backend.MethodNotImplementedError,
				"no backend handled operation %s for %s", operations[i].Operation, ct)
		}
		// is not last operations so we repass target to new source stream
		if !isLast {
			buf := target.(*bytes.Buffer)
			source = image.NewBuffered(buf.Bytes())
		}
	}

	return output, err
}

func operate(ctx context.Context, dst io.Writer, b backend.Backend, img *image.ImageFile, operation Operation, options *backend.Options) error {
	switch operation {
	case Noop:
		_, err := io.Copy(dst, img.Stream)
		return err
	case Flip:
		return b.Flip(ctx, dst, img, options)
	case Rotate:
		return b.Rotate(ctx, dst, img, options)
	case Resize:
		return b.Resize(ctx, dst, img, options)
	case Thumbnail:
		return b.Thumbnail(ctx, dst, img, options)
	case Fit:
		return b.Fit(ctx, dst, img, options)
	case Flat:
		return b.Flat(ctx, dst, img, options)
	case Effect:
		return b.Effect(ctx, dst, img, options)
	default:
		return fmt.Errorf("operation not found for %s", operation)
	}
}
