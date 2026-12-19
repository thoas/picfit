package image

import "mime"

type Format int

// Image file formats.
const (
	JPEG Format = iota
	PNG
	GIF
	TIFF
	BMP
	WEBP
	AVIF
	JXL
)

// Go's builtin mime table does not know these extensions,
// the system one (/etc/mime.types) may be missing in containers.
func init() {
	for ext, contentType := range map[string]string{
		".heic": "image/heic",
		".ico":  "image/vnd.microsoft.icon",
		".heif": "image/heif",
		".jxl":  "image/jxl",
		".svg":  "image/svg+xml",
		".tif":  "image/tiff",
		".tiff": "image/tiff",
	} {
		if mime.TypeByExtension(ext) == "" {
			_ = mime.AddExtensionType(ext, contentType)
		}
	}
}
