package backend

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	imagefile "github.com/thoas/picfit/image"
)

// encodeWith resizes schwarzy.jpg with the vips backend and encoding.
func encodeWith(t *testing.T, encoding *Encoding, format imagefile.Format) []byte {
	t.Helper()
	b := NewVips(0, nil)
	b.Encoding = encoding
	return run(t, b, resizeFunc, readFixture(t, "schwarzy.jpg"), Options{Width: 300, Format: format, Quality: 80})
}

func TestVipsDefaultEncodingIsLibvipsDefault(t *testing.T) {
	// a nil Encoding is the libvips default effort, not the zero effort vipsgen would pass
	defaults := DefaultEncoding()
	assert.Equal(t, encodeWith(t, &defaults, imagefile.WEBP), encodeWith(t, nil, imagefile.WEBP))
	assert.NotEqual(t, encodeWith(t, &Encoding{WebpEffort: 0, AvifEffort: 4}, imagefile.WEBP), encodeWith(t, nil, imagefile.WEBP))
}

func TestVipsWebpEffort(t *testing.T) {
	fastest := encodeWith(t, &Encoding{WebpEffort: 0, AvifEffort: 4}, imagefile.WEBP)
	smallest := encodeWith(t, &Encoding{WebpEffort: 6, AvifEffort: 4}, imagefile.WEBP)
	assert.Less(t, len(smallest), len(fastest))
	_, format := decodeConfig(t, smallest)
	assert.Equal(t, "webp", format)
}

func TestVipsAvifEffort(t *testing.T) {
	fastest := encodeWith(t, &Encoding{AvifEffort: 0, WebpEffort: 4}, imagefile.AVIF)
	defaults := encodeWith(t, nil, imagefile.AVIF)
	require.NotEmpty(t, fastest)
	assert.NotEqual(t, fastest, defaults)
	// the default effort is 2
	assert.Equal(t, encodeWith(t, &Encoding{AvifEffort: 2, WebpEffort: 4}, imagefile.AVIF), defaults)
}

func TestPngCompression(t *testing.T) {
	data := readFixture(t, "avatar.png")
	for name, b := range map[string]func(*Encoding) Backend{
		"vips":    func(e *Encoding) Backend { v := NewVips(0, nil); v.Encoding = e; return v },
		"goimage": func(e *Encoding) Backend { return &GoImage{Encoding: e} },
	} {
		t.Run(name, func(t *testing.T) {
			fast := run(t, b(&Encoding{PngCompression: 1}), resizeFunc, data, Options{Width: 300, Format: imagefile.PNG})
			best := run(t, b(&Encoding{PngCompression: 9}), resizeFunc, data, Options{Width: 300, Format: imagefile.PNG})
			assert.Less(t, len(best), len(fast))
			// 0 is the encoder default
			assert.Equal(t, run(t, b(nil), resizeFunc, data, Options{Width: 300, Format: imagefile.PNG}),
				run(t, b(&Encoding{}), resizeFunc, data, Options{Width: 300, Format: imagefile.PNG}))
		})
	}
}
