package middleware

import (
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/thoas/picfit/constants"
)

const maxClientHintDPR = 5

// clientHintHeaders are requested from browsers with Accept-CH, and responses vary on them.
var clientHintHeaders = []string{"Sec-CH-DPR", "Sec-CH-Width", "DPR", "Width"}

// ApplyClientHints completes params with the client hints of the request headers:
// the Width hint, in physical pixels, is the width of a request with no width and no height,
// the DPR hint is the dpr of a request with no dpr. It reports whether params changed.
func ApplyClientHints(params map[string]any, header http.Header) bool {
	if hasParam(params, constants.WidthParamName) || hasParam(params, constants.HeightParamName) {
		return applyDPRHint(params, header)
	}

	if width, err := strconv.Atoi(clientHint(header, "Sec-CH-Width", "Width")); err == nil && width > 0 {
		// the Width hint already counts the device pixel ratio
		params[constants.WidthParamName] = strconv.Itoa(width)
		return true
	}

	return applyDPRHint(params, header)
}

func applyDPRHint(params map[string]any, header http.Header) bool {
	if hasParam(params, constants.DPRParamName) {
		return false
	}
	dpr, err := strconv.ParseFloat(clientHint(header, "Sec-CH-DPR", "DPR"), 64)
	if err != nil || math.IsNaN(dpr) || dpr <= 0 {
		return false
	}
	// two decimals are enough, and keep the number of cached versions low
	dpr = math.Min(math.Round(dpr*100)/100, maxClientHintDPR)
	if dpr <= 0 || dpr == 1 {
		return false
	}
	params[constants.DPRParamName] = strconv.FormatFloat(dpr, 'f', -1, 64)
	return true
}

func clientHint(header http.Header, names ...string) string {
	for _, name := range names {
		if value := strings.TrimSpace(header.Get(name)); value != "" {
			return value
		}
	}
	return ""
}

func hasParam(params map[string]any, name string) bool {
	value, ok := params[name]
	return ok && value != ""
}
