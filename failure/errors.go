package failure

import (
	"errors"
	"fmt"
)

var (
	// ErrFileNotExists is an error when image does not exist on storage
	ErrFileNotExists = errors.New("File does not exist")

	// ErrKeyNotExists is an error when image does not exist on storage
	ErrKeyNotExists = errors.New("Key does not exist")

	// ErrQuality is an error when the quality requested is higher than expected
	ErrQuality = errors.New("Quality should be <= 100")

	// ErrUnprocessable is an error when parameters are missing
	ErrUnprocessable = errors.New("Unprocessable request, missing parameters")

	// ErrFileNotModified is an error when file is not modified
	ErrFileNotModified = errors.New("File not modified")

	// ErrFileMaxDimensions is an error when file max dimensions is reached
	ErrFileMaxDimensions = fmt.Errorf("Maximum of dimensions exceeded")

	// ErrFileMaxSize is an error when the source file is too large
	ErrFileMaxSize = errors.New("Maximum source file size exceeded")

	// ErrFileMaxFrames is an error when an animated source has too many frames
	ErrFileMaxFrames = errors.New("Maximum of animation frames exceeded")

	// ErrSourceUnavailable is an error when the source cannot be retrieved: network error,
	// error status of the source url, unavailable source storage. Answered with 502.
	ErrSourceUnavailable = errors.New("Source image cannot be retrieved")

	// ErrSourceTimeout is an error when the source takes too long to retrieve. Answered with 504.
	ErrSourceTimeout = errors.New("Source image retrieval timed out")

	// ErrUnprocessableImage is an error when the source cannot be decoded or transformed. Answered with 422.
	ErrUnprocessableImage = errors.New("Image cannot be processed")

	// ErrTransformTimeout is an error when the processing exceeds transform_timeout. Answered with 503.
	ErrTransformTimeout = errors.New("Image processing timed out")

	// ErrStoreUnavailable is an error when the key/value store cannot be reached. Answered with 503.
	ErrStoreUnavailable = errors.New("Store is unavailable")
)

// StatusClientClosedRequest is the status logged when the client leaves before the response.
const StatusClientClosedRequest = 499
