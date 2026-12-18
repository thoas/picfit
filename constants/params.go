package constants

const (
	ForceParamName     = "force"
	SigParamName       = "sig"
	OperationParamName = "op"
	FormatParamName    = "fmt"
	// AutoFormatCtx is the context key of the format negotiated from the Accept header,
	// it is part of the cache key without being a request parameter.
	AutoFormatCtx = "auto_fmt"
)
