package failure

import (
	"context"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/mholt/binding"

	httppkg "github.com/thoas/picfit/http"
)

type Handler func(*gin.Context) error

// statuses are the responses of the expected errors, the first match wins.
var statuses = []struct {
	err    error
	status int
	// logged errors are server side errors worth investigating, their message is the response body
	logged bool
}{
	{ErrFileNotModified, http.StatusNotModified, false},
	{ErrFileNotExists, http.StatusNotFound, false},
	{ErrKeyNotExists, http.StatusNotFound, false},
	{ErrFileMaxDimensions, http.StatusUnprocessableEntity, false},
	{ErrUnprocessableImage, http.StatusUnprocessableEntity, true},
	{ErrSourceUnavailable, http.StatusBadGateway, true},
	{ErrSourceTimeout, http.StatusGatewayTimeout, true},
	{ErrTransformTimeout, http.StatusServiceUnavailable, true},
	{ErrStoreUnavailable, http.StatusServiceUnavailable, true},
}

// Handle answers the errors of h: expected errors get their status,
// the others panic so that the recover middleware answers 500 and Sentry reports them.
func Handle(h Handler) gin.HandlerFunc {
	return func(c *gin.Context) {
		err := h(c)
		if err == nil {
			return
		}

		if errors.Is(err, httppkg.ErrURLNotAllowed) {
			c.String(http.StatusBadRequest, "URL is not allowed")
			c.Abort()
			return
		}

		var bindingErrors binding.Errors
		if errors.As(err, &bindingErrors) {
			c.String(http.StatusBadRequest, bindingErrors.Error())
			c.Abort()
			return
		}

		// the client left: there is nobody to answer
		if errors.Is(err, context.Canceled) && c.Request.Context().Err() != nil {
			c.AbortWithStatus(StatusClientClosedRequest)
			return
		}

		for _, s := range statuses {
			if !errors.Is(err, s.err) {
				continue
			}
			if !s.logged {
				c.AbortWithStatus(s.status)
				return
			}
			c.Error(err)
			// the generic message, the error itself can contain internal urls and paths
			c.String(s.status, s.err.Error())
			c.Abort()
			return
		}

		c.Error(err)
		panic(err)
	}
}
