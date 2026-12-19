package picfit

import (
	"encoding/base64"
	"fmt"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/thoas/picfit/constants"
)

// SourceURL returns the source url of the request: the url parameter, or else the url_b64 parameter,
// the url encoded in URL-safe base64, with or without padding. url_b64 avoids encoding the url in the
// query string, and the issues of the proxies and CDNs which decode or reorder it.
func SourceURL(c *gin.Context) (string, error) {
	if value := c.Query(constants.URLParamName); value != "" {
		return value, nil
	}
	value := c.Query(constants.URLBase64ParamName)
	if value == "" {
		return "", nil
	}
	decoded, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(value, "="))
	if err != nil || len(decoded) == 0 {
		return "", fmt.Errorf("parameter %q is not valid URL-safe base64", constants.URLBase64ParamName)
	}
	return string(decoded), nil
}
