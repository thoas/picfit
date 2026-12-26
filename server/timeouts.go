package server

import (
	"fmt"
	"time"

	"github.com/thoas/picfit/config"
)

// timeouts are the timeouts of the HTTP server.
type timeouts struct {
	readHeader time.Duration
	read       time.Duration
	idle       time.Duration
	shutdown   time.Duration
}

// newTimeouts reads the timeouts of the options, in seconds, their default when absent.
func newTimeouts(options *config.Options) (timeouts, error) {
	var t timeouts
	for _, option := range []struct {
		name         string
		value        *int
		defaultValue int
		timeout      *time.Duration
	}{
		{"read_header_timeout", options.ReadHeaderTimeout, config.DefaultReadHeaderTimeout, &t.readHeader},
		{"read_timeout", options.ReadTimeout, config.DefaultReadTimeout, &t.read},
		{"idle_timeout", options.IdleTimeout, config.DefaultIdleTimeout, &t.idle},
		{"shutdown_timeout", options.ShutdownTimeout, config.DefaultShutdownTimeout, &t.shutdown},
	} {
		seconds := option.defaultValue
		if option.value != nil {
			seconds = *option.value
		}
		if seconds < 0 {
			return timeouts{}, fmt.Errorf("options.%s: %d is negative", option.name, seconds)
		}
		*option.timeout = time.Duration(seconds) * time.Second
	}
	return t, nil
}
