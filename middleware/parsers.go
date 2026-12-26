package middleware

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/thoas/picfit"
	"github.com/thoas/picfit/constants"
	"github.com/thoas/picfit/engine"
	"github.com/thoas/picfit/failure"
	httppkg "github.com/thoas/picfit/http"
	"github.com/thoas/picfit/image"
	"github.com/thoas/picfit/util"
)

var (
	parametersReg = regexp.MustCompile(`(?:(?P<sig>\w+)/)?(?P<op>\w+)/(?:(?P<w>\d+))?x(?:(?P<h>\d+))?/(?P<path>[\w\-/.]+)`)
	reresults     = parametersReg.SubexpNames()
)

// ParametersParser matches parameters to query string
func ParametersParser() gin.HandlerFunc {
	return func(c *gin.Context) {
		result := c.Param("parameters")

		if result != "" {
			match := parametersReg.FindStringSubmatch(result)
			if match != nil {
				parameters := make(map[string]any)

				for i, name := range reresults {
					if i != 0 && match[i] != "" {
						parameters[name] = match[i]
					}
				}

				c.Set("parameters", parameters)
			}
		} else {
			if c.Query(constants.URLParamName) == "" && c.Query(constants.URLBase64ParamName) == "" && c.Query("path") == "" {
				c.String(http.StatusBadRequest, "Request should contains parameters or query string")
				c.Abort()
				return
			}
		}

		c.Next()
	}
}

// KeyParser injects an unique key from query parameters
func KeyParser() gin.HandlerFunc {
	return func(c *gin.Context) {
		queryString := make(map[string]any)

		params, exists := c.Get("parameters")
		if exists {
			queryString = params.(map[string]any)
		}

		setParamsFromURLValues(queryString, c.Request.URL.Query())
		if len(queryString) != 0 {
			setKey(c, queryString)
			c.Set("parameters", queryString)
		}

		c.Next()
	}
}

func setParamsFromURLValues(params map[string]any, values url.Values) map[string]any {
	for k, v := range values {
		if k != constants.OperationParamName {
			params[k] = v[0]
			continue
		}

		var operations []string
		op, ok := params[k].(string)
		if ok {
			operations = append(operations, op)
		}
		operations = append(operations, v...)

		if len(operations) > 1 {
			params[k] = operations
		} else if len(operations) == 1 {
			params[k] = operations[0]
		}
	}

	return util.SortMapString(params)
}

// URLParser extracts the url query string and add a url.URL to the context
func URLParser(mimetypeDetectorType string, processor *picfit.Processor) gin.HandlerFunc {
	policy := processor.URLFetchPolicy()
	// the detection of the mimetype fetches the url too: with the client of the sources,
	// which refuses the cloud metadata services whatever the policy
	mimetypeDetector := image.GetMimetypeDetectorWithClient(mimetypeDetectorType, processor.URLClient())

	return func(c *gin.Context) {
		if storeKey := c.MustGet("key").(string); storeKey != "" {
			exists, err := processor.KeyExists(c.Request.Context(), storeKey)
			if err != nil {
				// the response was empty with a 200 status
				c.Error(err)
				c.String(http.StatusServiceUnavailable, failure.ErrStoreUnavailable.Error())
				c.Abort()
				return
			}
			if exists {
				// the source is still needed when the stored image is processed again: forced, or
				// purged from the storage. The fetch policy applies when it is downloaded.
				if value, err := picfit.SourceURL(c); err == nil && value != "" {
					if url, err := url.Parse(value); err == nil {
						c.Set("url", url)
					}
				}
				c.Next()
				return
			}
		}

		value, err := picfit.SourceURL(c)
		if err != nil {
			c.String(http.StatusBadRequest, err.Error())
			c.Abort()
			return
		}
		if value != "" {
			url, err := url.Parse(value)
			if err != nil {
				c.String(http.StatusBadRequest, fmt.Sprintf("URL %s is not valid", value))
				c.Abort()
				return
			}

			if err := policy.ValidateURL(url); err != nil {
				c.String(http.StatusBadRequest, "URL is not allowed")
				c.Abort()
				return
			}

			mimetype, err := mimetypeDetector(url)
			if errors.Is(err, httppkg.ErrURLNotAllowed) {
				c.String(http.StatusBadRequest, "URL is not allowed")
				c.Abort()
				return
			}
			if err != nil && processor.HasFallbackImage() {
				// the source cannot be retrieved, the fallback image is displayed
				c.Set("url", url)
				c.Next()
				return
			}

			_, ok := image.Extensions[mimetype]
			if !ok {
				c.String(http.StatusBadRequest, fmt.Sprintf("Mimetype %s is not supported", mimetype))
				c.Abort()
				return
			}

			c.Set("url", url)
			c.Set("mimetype", mimetype)
		}

		c.Next()
	}
}

// OperationParser extracts the operation and add it to the context
func OperationParser() gin.HandlerFunc {
	return func(c *gin.Context) {
		parameters := c.MustGet("parameters").(map[string]any)

		operation, ok := parameters[constants.OperationParamName].(string)
		if ok && operation != "" {
			if _, k := engine.Operations[operation]; !k {
				c.String(http.StatusBadRequest, fmt.Sprintf("Invalid method %s or invalid parameters", operation))
				c.Abort()
				return
			}
			c.Set(constants.OperationParamName, operation)
			c.Next()
			return
		}

		operations, ok := parameters[constants.OperationParamName].([]string)
		if !ok || len(operations) == 0 {
			c.String(http.StatusBadRequest, fmt.Sprintf("`%s` parameter or query string cannot be empty", constants.OperationParamName))
			c.Abort()
			return
		}

		for i := range operations {
			_, ok := engine.Operations[operations[i]]
			if !ok {
				params := make(map[string]string)
				for p := range strings.SplitSeq(operations[i], " ") {
					l := strings.Split(p, ":")
					if len(l) > 1 {
						params[l[0]] = l[1]
					}
				}

				v, exists := params[constants.OperationParamName]
				if !exists {
					c.String(http.StatusBadRequest, fmt.Sprintf("`%s` parameter or query string cannot be empty", constants.OperationParamName))
					c.Abort()
					return
				} else if _, ok := engine.Operations[v]; !ok {
					c.String(http.StatusBadRequest, fmt.Sprintf("Invalid method %s or invalid parameters", operations[i]))
					c.Abort()
					return
				}
			}
		}

		c.Set("op", operations)
		c.Next()
	}
}
