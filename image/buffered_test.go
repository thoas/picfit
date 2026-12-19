package image

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type sized struct {
	io.Reader
	size int64
}

func (s sized) Size() int64 { return s.size }

func TestReadAllBuffered(t *testing.T) {
	data := []byte("picfit")
	stream := NewBuffered(data)

	got, err := ReadAll(stream)
	require.NoError(t, err)
	assert.Equal(t, data, got)
	// not copied
	assert.Same(t, &data[0], &got[0])
	// consumed, like any reader
	rest, err := ReadAll(stream)
	require.NoError(t, err)
	assert.Empty(t, rest)

	// partially read: the rest is read
	stream = NewBuffered(data)
	_, err = stream.Read(make([]byte, 3))
	require.NoError(t, err)
	_, unread := stream.Unread()
	assert.False(t, unread)
	got, err = ReadAll(stream)
	require.NoError(t, err)
	assert.Equal(t, []byte("fit"), got)
}

func TestReadAllSized(t *testing.T) {
	data := bytes.Repeat([]byte("x"), 100_000)

	got, err := ReadAll(sized{Reader: bytes.NewReader(data), size: int64(len(data))})
	require.NoError(t, err)
	assert.Equal(t, data, got)
	// allocated at once
	assert.Less(t, cap(got), len(data)+2*bytes.MinRead)

	// a wrong or unknown size still reads everything
	for _, size := range []int64{-1, 10, 1 << 40} {
		got, err = ReadAll(sized{Reader: bytes.NewReader(data), size: size})
		require.NoError(t, err)
		assert.Equal(t, data, got)
	}

	got, err = ReadAll(strings.NewReader("plain"))
	require.NoError(t, err)
	assert.Equal(t, []byte("plain"), got)
}
