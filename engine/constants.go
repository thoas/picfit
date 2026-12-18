package engine

var (
	// ContentTypes are the output formats, by fmt keyword.
	ContentTypes = map[string]string{
		"avif": "image/avif",
		"bmp":  "image/bmp",
		"gif":  "image/gif",
		"jpeg": "image/jpeg",
		"jpg":  "image/jpeg",
		"jxl":  "image/jxl",
		"png":  "image/png",
		"webp": "image/webp",
	}

	// MimeTypes are the output content types handled by the default goimage backend.
	MimeTypes = []string{
		"image/avif",
		"image/bmp",
		"image/gif",
		"image/jpeg",
		"image/png",
		"image/webp",
	}
)
