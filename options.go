package picfit

// Option is a functional option.
type Option func(*Options)

// Options are server options.
type Options struct {
	Load     bool
	Async    bool
	Fallback bool
}

// NewOptions initializes server options.
func newOptions(opts ...Option) Options {
	opt := Options{}
	for _, o := range opts {
		o(&opt)
	}
	return opt
}

// WithLoad overrides load value.
func WithLoad(load bool) Option {
	return func(o *Options) {
		o.Load = load
	}
}

// WithAsync overrides async value.
func WithAsync(async bool) Option {
	return func(o *Options) {
		o.Async = async
	}
}

// WithFallback displays the fallback image when the source cannot be retrieved.
func WithFallback(fallback bool) Option {
	return func(o *Options) {
		o.Fallback = fallback
	}
}
