package backend

import (
	"context"
	"fmt"
	"io"

	"github.com/pkg/errors"
	"github.com/thoas/picfit/image"
)

// MethodNotImplementedError is an error returned if method is not implemented
var MethodNotImplementedError = errors.New("Not implemented")

// ErrInvalidOptions wraps the errors of options a backend cannot apply, answered with 400.
var ErrInvalidOptions = errors.New("invalid options")

// Options is the engine options
type Options struct {
	// Background is the hex color of the area added by Extend, empty for the default.
	Background string
	Color      string
	Degree     int
	// Extend pads the result of fit to exactly Width x Height.
	Extend bool
	Filter string
	// Focal is the point a thumbnail keeps in view when it crops, nil: its center.
	// It takes precedence over Gravity.
	Focal    *Focal
	Format   image.Format
	Gravity  string
	Height   int
	Images   []image.ImageFile
	Position string
	Quality  int
	Stick    string
	Upscale  bool
	Width    int
}

func (o Options) String() string {
	s := fmt.Sprintf("width:%d height:%d quality:%d upscale:%t",
		o.Width, o.Height, o.Quality, o.Upscale)
	if o.Gravity != "" {
		s += " gravity:" + o.Gravity
	}
	if o.Focal != nil {
		s += " focal:" + o.Focal.String()
	}
	if o.Extend {
		s += " extend:true"
	}
	if o.Background != "" {
		s += " background:" + o.Background
	}
	return s
}

// Encoding are the encoder settings which are not given by the request.
type Encoding struct {
	// AvifEffort is the CPU effort of the AVIF encoder, 0 (fastest) to 9, vips backend only.
	AvifEffort int
	// WebpEffort is the CPU effort of the WebP encoder, 0 (fastest) to 6, vips backend only.
	WebpEffort int
	// PngCompression is the zlib compression level of PNG, 1 to 9, 0: the encoder default.
	PngCompression int
}

// DefaultEncoding returns the default settings: the libvips default effort for WebP,
// a lower effort than the libvips default for AVIF, about 3 times faster for files 7% larger.
func DefaultEncoding() Encoding {
	return Encoding{AvifEffort: 2, WebpEffort: 4}
}

// orDefault returns e, or the defaults when it is nil.
func (e *Encoding) orDefault() Encoding {
	if e == nil {
		return DefaultEncoding()
	}
	return *e
}

// Engine is an interface to define an image engine
type Backend interface {
	Effect(ctx context.Context, dst io.Writer, img *image.ImageFile, options *Options) error
	Fit(ctx context.Context, dst io.Writer, img *image.ImageFile, options *Options) error
	Flat(ctx context.Context, dst io.Writer, background *image.ImageFile, options *Options) error
	Flip(ctx context.Context, dst io.Writer, img *image.ImageFile, options *Options) error
	Resize(ctx context.Context, dst io.Writer, img *image.ImageFile, options *Options) error
	Rotate(ctx context.Context, dst io.Writer, img *image.ImageFile, options *Options) error
	String() string
	Thumbnail(ctx context.Context, dst io.Writer, img *image.ImageFile, options *Options) error
}
