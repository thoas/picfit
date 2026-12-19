package constants

const (
	ForceParamName     = "force"
	SigParamName       = "sig"
	OperationParamName = "op"
	FormatParamName    = "fmt"
	// AutoFormatCtx is the context key of the format negotiated from the Accept header,
	// it is part of the cache key without being a request parameter.
	AutoFormatCtx = "auto_fmt"
	// FocalParamName is the point a thumbnail keeps in view: "x,y", from 0 to 1.
	FocalParamName = "focal"
	// PresetParamName names the presets applied to the request, separated by commas.
	PresetParamName = "preset"
	// URLParamName is the url of the source.
	URLParamName = "url"
	// URLBase64ParamName is the url of the source encoded in URL-safe base64.
	URLBase64ParamName = "url_b64"
	// FilenameParamName is the file name of the Content-Disposition header, without extension.
	FilenameParamName = "filename"
	// AttachmentParamName asks the browser to download the image instead of displaying it.
	AttachmentParamName = "attachment"
	// MaxBytesParamName is the maximum size of the result, reached by lowering the quality.
	MaxBytesParamName = "max_bytes"
	DPRParamName      = "dpr"
	WidthParamName    = "w"
	HeightParamName   = "h"
)
