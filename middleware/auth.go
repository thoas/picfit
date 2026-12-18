package middleware

import (
	"net/http"
	"slices"
	"strconv"

	"github.com/thoas/picfit/signature"

	"github.com/gin-gonic/gin"

	"github.com/thoas/picfit/config"
)

// Security wraps the request and confront sent parameters with secret key
func Security(secretKey string, algorithms []signature.Algorithm) gin.HandlerFunc {
	if len(algorithms) == 0 {
		algorithms = signature.Algorithms
	}
	return func(c *gin.Context) {
		if secretKey != "" {
			if !signature.VerifyParametersWith(secretKey, c.MustGet("parameters").(map[string]any), algorithms) {
				c.String(http.StatusUnauthorized, "Invalid signature")
				c.Abort()
				return
			}
		}

		c.Next()
	}
}

func RestrictIPAddresses(ipAddresses []string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if len(ipAddresses) > 0 {
			if !slices.Contains(ipAddresses, c.ClientIP()) {
				c.String(http.StatusUnauthorized, "Endpoint restricted")
				c.Abort()
				return
			}
		}

		c.Next()
	}
}

func RestrictSizes(sizes []config.AllowedSize) gin.HandlerFunc {
	handler := func(c *gin.Context, sizes []config.AllowedSize) {
		params := c.MustGet("parameters").(map[string]any)

		var w int
		var h int
		var err error

		// a size is restricted only when both dimensions are given
		width, _ := params["w"].(string)
		height, _ := params["h"].(string)

		if w, err = strconv.Atoi(width); err != nil {
			return
		}

		if h, err = strconv.Atoi(height); err != nil {
			return
		}

		ok := false
		for _, size := range sizes {
			if size.Height == h && size.Width == w {
				ok = true
				break
			}
		}

		if !ok {
			c.String(http.StatusForbidden, "Requested size not allowed")
			c.Abort()
		}
	}

	return func(c *gin.Context) {
		if len(sizes) > 0 {
			handler(c, sizes)
		}

		c.Next()
	}
}
