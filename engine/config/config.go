package config

import "fmt"

type Backends struct {
	Gifsicle *CommandBackend `mapstructure:"gifsicle"`
	GoImage  *Backend        `mapstructure:"goimage"`
	Vips     *VipsBackend    `mapstructure:"vips"`
}

type VipsBackend struct {
	Weight    int
	Mimetypes []string
	// Concurrency is the number of libvips worker threads per image, 0 uses the libvips default.
	Concurrency int
	// FastJpegShrink decodes JPEG sources at the smallest scale above the output size, faster and slightly softer.
	// nil: enabled.
	FastJpegShrink *bool `mapstructure:"fast_jpeg_shrink"`
	// UntrustedFormats enables formats libvips does not consider safe for untrusted input: svg, jxl.
	UntrustedFormats []string `mapstructure:"untrusted_formats"`
}

// FastJpegShrinkEnabled tells whether FastJpegShrink is enabled, the default.
func (v *VipsBackend) FastJpegShrinkEnabled() bool {
	return v.FastJpegShrink == nil || *v.FastJpegShrink
}

type Backend struct {
	Weight    int
	Mimetypes []string
}

type CommandBackend struct {
	Path      string
	Mimetypes []string
	Weight    int
}

// Config is the engine config
type Config struct {
	// AutoFormats are the formats served, by order of preference, to the clients
	// which accept them (Accept header) when the request has no fmt parameter.
	AutoFormats   []string  `mapstructure:"auto_formats"`
	Backends      *Backends `mapstructure:"backends"`
	DefaultFormat string    `mapstructure:"default_format"`
	Format        string    `mapstructure:"format"`
	// Quality is the quality of the lossy formats, JpegQuality and WebpQuality override it.
	Quality int `mapstructure:"quality"`
	// JpegQuality is the quality of JPEG, 0: Quality.
	JpegQuality int `mapstructure:"jpeg_quality"`
	// WebpQuality is the quality of WebP, 0: Quality.
	WebpQuality int `mapstructure:"webp_quality"`
	// PngCompression is the zlib compression level of PNG, 1 to 9, 0: the encoder default.
	PngCompression int `mapstructure:"png_compression"`
	// AvifEffort is the CPU effort of the AVIF encoder, 0 (fastest) to 9, nil: 2.
	AvifEffort *int `mapstructure:"avif_effort"`
	// WebpEffort is the CPU effort of the WebP encoder, 0 (fastest) to 6, nil: 4, the libvips default.
	WebpEffort *int `mapstructure:"webp_effort"`
	// FaceDetection enables gravity=face.
	FaceDetection *FaceDetection `mapstructure:"face_detection"`
}

// FaceDetection configures the detection of faces of gravity=face.
type FaceDetection struct {
	Enabled bool
	// MinScore is the confidence below which a detection is not a face, 0: 5.
	MinScore float64 `mapstructure:"min_score"`
}

// FaceDetectionEnabled tells whether gravity=face detects faces.
func (c Config) FaceDetectionEnabled() bool {
	return c.FaceDetection != nil && c.FaceDetection.Enabled
}

// Validate checks the ranges of the encoder settings.
func (c Config) Validate() error {
	checks := []struct {
		name     string
		value    *int
		min, max int
	}{
		{"quality", &c.Quality, 0, 100},
		{"jpeg_quality", &c.JpegQuality, 0, 100},
		{"webp_quality", &c.WebpQuality, 0, 100},
		{"png_compression", &c.PngCompression, 0, 9},
		{"avif_effort", c.AvifEffort, 0, 9},
		{"webp_effort", c.WebpEffort, 0, 6},
	}
	if c.FaceDetection != nil && c.FaceDetection.MinScore < 0 {
		return fmt.Errorf("engine.face_detection.min_score: %g is negative", c.FaceDetection.MinScore)
	}
	for _, check := range checks {
		if check.value != nil && (*check.value < check.min || *check.value > check.max) {
			return fmt.Errorf("engine.%s: %d is not between %d and %d", check.name, *check.value, check.min, check.max)
		}
	}
	return nil
}
