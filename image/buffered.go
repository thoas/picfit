package image

import (
	"bytes"
	"io"
)

// maxSizeHint bounds the memory allocated ahead from a size announced by a source.
const maxSizeHint = 256 << 20

// Buffered is a stream whose content is already in memory: ReadAll returns it without copying it.
// The content must not be modified.
type Buffered struct {
	*bytes.Reader
	data []byte
}

// NewBuffered returns a stream of data.
func NewBuffered(data []byte) *Buffered {
	return &Buffered{Reader: bytes.NewReader(data), data: data}
}

// Unread returns the content when nothing was read yet.
func (b *Buffered) Unread() ([]byte, bool) {
	return b.data, int64(b.Len()) == b.Size()
}

// Close implements io.Closer.
func (b *Buffered) Close() error {
	return nil
}

// Sized is a stream which knows the size of its content, such as an HTTP body with a Content-Length.
type Sized interface {
	io.Reader
	// Size returns the size of the content in bytes, -1 when it is unknown.
	Size() int64
}

// ReadAll reads r until EOF. The content of an unread Buffered is returned without being copied,
// and the size of a Sized stream is allocated at once instead of growing a buffer.
func ReadAll(r io.Reader) ([]byte, error) {
	switch stream := r.(type) {
	case *Buffered:
		if data, ok := stream.Unread(); ok {
			_, err := stream.Seek(0, io.SeekEnd)
			return data, err
		}
	case Sized:
		if size := stream.Size(); size > 0 && size <= maxSizeHint {
			buf := bytes.NewBuffer(make([]byte, 0, size+bytes.MinRead))
			_, err := buf.ReadFrom(stream)
			return buf.Bytes(), err
		}
	}
	return io.ReadAll(r)
}
