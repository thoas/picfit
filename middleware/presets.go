package middleware

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/thoas/picfit/constants"
	"github.com/thoas/picfit/hash"
	"github.com/thoas/picfit/util"
)

// presetReservedParams cannot be set by a preset: they name the source or protect the request.
var presetReservedParams = []string{
	"path",
	constants.URLParamName,
	constants.URLBase64ParamName,
	constants.ForceParamName,
	constants.PresetParamName,
	constants.SigParamName,
}

// Presets are named sets of parameters.
type Presets map[string]url.Values

// ParsePresets parses presets written in query string form, e.g. "op=thumbnail&w=200&h=200".
func ParsePresets(raw map[string]string) (Presets, error) {
	presets := make(Presets, len(raw))
	for name, query := range raw {
		values, err := url.ParseQuery(query)
		if err != nil {
			return nil, fmt.Errorf("preset %q: %w", name, err)
		}
		if len(values) == 0 {
			return nil, fmt.Errorf("preset %q has no parameter", name)
		}
		for _, param := range presetReservedParams {
			if values.Has(param) {
				return nil, fmt.Errorf("preset %q cannot set %q", name, param)
			}
		}
		// configuration keys are case insensitive
		presets[strings.ToLower(name)] = values
	}
	return presets, nil
}

// Apply adds to params the parameters of the presets named in names, separated by commas.
// Parameters of the request win over presets, and a preset wins over the presets before it.
func (p Presets) Apply(params map[string]any, names string) error {
	merged := url.Values{}
	for name := range strings.SplitSeq(names, ",") {
		values, ok := p[strings.ToLower(strings.TrimSpace(name))]
		if !ok {
			return fmt.Errorf("unknown preset %q", strings.TrimSpace(name))
		}
		for k, v := range values {
			merged[k] = v
		}
	}

	for k, v := range merged {
		if current, ok := params[k]; ok && current != "" {
			continue
		}
		if k == constants.OperationParamName && len(v) > 1 {
			params[k] = append([]string(nil), v...)
			continue
		}
		params[k] = v[0]
	}
	delete(params, constants.PresetParamName)
	return nil
}

// presetOnlyParams are the parameters a request can have with only_presets.
var presetOnlyParams = []string{
	"path",
	constants.URLParamName,
	constants.URLBase64ParamName,
	constants.ForceParamName,
	constants.PresetParamName,
	constants.SigParamName,
	constants.FilenameParamName,
	constants.AttachmentParamName,
}

// responseParams change the response headers, not the image: they are not part of the cache key.
var responseParams = []string{
	constants.FilenameParamName,
	constants.AttachmentParamName,
}

// ExpanderOptions configure ParametersExpander.
type ExpanderOptions struct {
	Presets Presets
	// ClientHints applies the DPR and Width client hints.
	ClientHints bool
	// OnlyPresets refuses the requests with other parameters than presets and the source.
	OnlyPresets bool
}

// checkOnlyPresets returns an error when params do not come from presets only.
func checkOnlyPresets(params map[string]any) error {
	for name := range params {
		if !slices.Contains(presetOnlyParams, name) {
			return fmt.Errorf("parameter %q is not allowed, only presets are", name)
		}
	}
	if _, ok := params[constants.PresetParamName]; !ok {
		return fmt.Errorf("parameter %q is required", constants.PresetParamName)
	}
	return nil
}

// ParametersExpander completes the parameters of the request with its presets and client hints,
// once the signature of the request is verified, and updates the cache key.
func ParametersExpander(opts ExpanderOptions) gin.HandlerFunc {
	presets, clientHints := opts.Presets, opts.ClientHints
	return func(c *gin.Context) {
		value, ok := c.Get("parameters")
		if !ok {
			c.Next()
			return
		}
		params := value.(map[string]any)
		changed := false

		if opts.OnlyPresets {
			if err := checkOnlyPresets(params); err != nil {
				c.String(http.StatusBadRequest, err.Error())
				c.Abort()
				return
			}
		}

		if names, ok := params[constants.PresetParamName].(string); ok {
			if err := presets.Apply(params, names); err != nil {
				c.String(http.StatusBadRequest, err.Error())
				c.Abort()
				return
			}
			changed = true
		}

		if clientHints {
			c.Header("Accept-CH", strings.Join(clientHintHeaders, ", "))
			c.Writer.Header().Add("Vary", strings.Join(clientHintHeaders, ", "))
			if ApplyClientHints(params, c.Request.Header) {
				changed = true
			}
		}

		if changed {
			setKey(c, params)
		}

		c.Next()
	}
}

// setKey stores in the context the cache key of the parameters.
func setKey(c *gin.Context, params map[string]any) {
	sorted := util.SortMapString(params)
	delete(sorted, constants.SigParamName)
	delete(sorted, constants.ForceParamName)
	for _, name := range responseParams {
		delete(sorted, name)
	}
	if _, ok := sorted[constants.FormatParamName]; !ok {
		if format, ok := c.Get(constants.AutoFormatCtx); ok {
			sorted[constants.AutoFormatCtx] = format
		}
	}
	if len(sorted) == 0 {
		return
	}
	c.Set("key", hash.Tokey(hash.Serialize(sorted)))
}
