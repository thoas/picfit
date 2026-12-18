package middleware

import (
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/thoas/picfit/constants"
	"github.com/thoas/picfit/engine"
)

// FormatNegotiator picks the output format from the Accept header of the request
// among autoFormats, when the request has no fmt parameter and no format is forced.
// The format is stored in the context under constants.AutoFormatCtx.
func FormatNegotiator(autoFormats []string, forcedFormat string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if len(autoFormats) == 0 || forcedFormat != "" || c.Query(constants.FormatParamName) != "" {
			c.Next()
			return
		}

		// caches must store a version per Accept header
		c.Writer.Header().Add("Vary", "Accept")

		if format := NegotiateFormat(c.GetHeader("Accept"), autoFormats); format != "" {
			c.Set(constants.AutoFormatCtx, format)
		}

		c.Next()
	}
}

// NegotiateFormat returns the first of formats whose content type is explicitly accepted.
// Wildcards are ignored: browsers send image/* without supporting every format.
func NegotiateFormat(accept string, formats []string) string {
	accepted := map[string]bool{}
	for mediaRange := range strings.SplitSeq(accept, ",") {
		parts := strings.Split(mediaRange, ";")
		mediaType := strings.ToLower(strings.TrimSpace(parts[0]))
		q := 1.0
		for _, param := range parts[1:] {
			key, value, ok := strings.Cut(strings.TrimSpace(param), "=")
			if ok && strings.EqualFold(strings.TrimSpace(key), "q") {
				if v, err := strconv.ParseFloat(strings.TrimSpace(value), 64); err == nil {
					q = v
				}
			}
		}
		accepted[mediaType] = q > 0
	}

	for _, format := range formats {
		if contentType, ok := engine.ContentTypes[format]; ok && accepted[contentType] {
			return format
		}
	}
	return ""
}
