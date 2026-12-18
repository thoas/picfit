package config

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
	// UntrustedFormats enables formats libvips does not consider safe for untrusted input: svg, jxl.
	UntrustedFormats []string `mapstructure:"untrusted_formats"`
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
	AutoFormats     []string  `mapstructure:"auto_formats"`
	Backends        *Backends `mapstructure:"backends"`
	DefaultFormat   string    `mapstructure:"default_format"`
	Format          string    `mapstructure:"format"`
	Quality         int       `mapstructure:"quality"`
	MaxBufferSize   int       `mapstructure:"max_buffer_size"`
	ImageBufferSize int       `mapstructure:"image_buffer_size"`
	JpegQuality     int       `mapstructure:"jpeg_quality"`
	PngCompression  int       `mapstructure:"png_compression"`
	WebpQuality     int       `mapstructure:"webp_quality"`
}
