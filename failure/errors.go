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
)
