package image

var (
	// Extensions maps the source content types picfit accepts to their extension.
	Extensions = map[string]string{
		"image/avif":    "avif",
		"image/bmp":     "bmp",
		"image/gif":     "gif",
		"image/heic":    "heic",
		"image/heif":    "heif",
		"image/jpeg":    "jpg",
		"image/jxl":     "jxl",
		"image/png":     "png",
		"image/svg+xml": "svg",
		"image/tiff":    "tiff",
		"image/webp":    "webp",
		// icons are converted to png before their processing
		"image/vnd.microsoft.icon": "ico",
		"image/x-icon":             "ico",
	}

	HeaderKeys = []string{
		"Age",
		"Content-Type",
		"Date",
		"Etag",
		"Last-Modified",
	}
)
