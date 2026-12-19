package image

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// icoImage is an image of an icon: PNG data, or a bitmap without file header.
type icoImage struct {
	width, height, bitCount int
	data                    []byte
}

// buildICO writes an icon with images.
func buildICO(images ...icoImage) []byte {
	var buf bytes.Buffer
	binary.Write(&buf, binary.LittleEndian, []uint16{0, 1, uint16(len(images))})
	offset := 6 + 16*len(images)
	for _, img := range images {
		buf.Write([]byte{byte(img.width % 256), byte(img.height % 256), 0, 0})
		binary.Write(&buf, binary.LittleEndian, []uint16{1, uint16(img.bitCount)})
		binary.Write(&buf, binary.LittleEndian, []uint32{uint32(len(img.data)), uint32(offset)})
		offset += len(img.data)
	}
	for _, img := range images {
		buf.Write(img.data)
	}
	return buf.Bytes()
}

// buildBitmap writes a bitmap of an icon from pixel(x, y), with the transparency mask of masked(x, y).
func buildBitmap(width, height, bitCount int, palette []color.NRGBA, pixel func(x, y int) []byte, masked func(x, y int) bool) []byte {
	var buf bytes.Buffer
	binary.Write(&buf, binary.LittleEndian, uint32(40))
	binary.Write(&buf, binary.LittleEndian, []int32{int32(width), int32(2 * height)})
	binary.Write(&buf, binary.LittleEndian, []uint16{1, uint16(bitCount)})
	binary.Write(&buf, binary.LittleEndian, []uint32{0, 0, 0, 0, uint32(len(palette)), 0})
	for _, c := range palette {
		buf.Write([]byte{c.B, c.G, c.R, 0})
	}
	stride := (width*bitCount + 31) / 32 * 4
	for y := height - 1; y >= 0; y-- {
		row := make([]byte, stride)
		for x := range width {
			p := pixel(x, y)
			if bitCount < 8 {
				row[x*bitCount/8] |= p[0] << (8 - bitCount - x*bitCount%8)
			} else {
				copy(row[x*bitCount/8:], p)
			}
		}
		buf.Write(row)
	}
	maskStride := (width + 31) / 32 * 4
	for y := height - 1; y >= 0; y-- {
		row := make([]byte, maskStride)
		for x := range width {
			if masked != nil && masked(x, y) {
				row[x/8] |= 0x80 >> (x % 8)
			}
		}
		buf.Write(row)
	}
	return buf.Bytes()
}

func decodePNG(t *testing.T, data []byte) image.Image {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(data))
	require.NoError(t, err)
	return img
}

func nrgba(c color.Color) color.NRGBA {
	return color.NRGBAModel.Convert(c).(color.NRGBA)
}

func TestICOToPNG(t *testing.T) {
	red := color.NRGBA{R: 255, A: 255}
	blue := color.NRGBA{B: 255, A: 255}

	t.Run("32 bits with alpha", func(t *testing.T) {
		data := buildICO(icoImage{4, 2, 32, buildBitmap(4, 2, 32, nil, func(x, y int) []byte {
			if y == 0 {
				return []byte{0, 0, 255, 255} // red, top row
			}
			return []byte{255, 0, 0, 128} // half transparent blue
		}, nil)})
		img := decodePNG(t, must(ICOToPNG(data)))
		assert.Equal(t, image.Rect(0, 0, 4, 2), img.Bounds())
		assert.Equal(t, red, nrgba(img.At(0, 0)))
		assert.Equal(t, color.NRGBA{B: 255, A: 128}, nrgba(img.At(3, 1)))
	})

	t.Run("24 bits with mask", func(t *testing.T) {
		data := buildICO(icoImage{3, 3, 24, buildBitmap(3, 3, 24, nil, func(x, y int) []byte {
			return []byte{0, 0, 255}
		}, func(x, y int) bool { return x == 2 && y == 0 })})
		img := decodePNG(t, must(ICOToPNG(data)))
		assert.Equal(t, red, nrgba(img.At(0, 0)))
		assert.Equal(t, uint8(0), nrgba(img.At(2, 0)).A, "masked pixel")
		assert.Equal(t, uint8(255), nrgba(img.At(2, 2)).A)
	})

	t.Run("1 bit palette", func(t *testing.T) {
		data := buildICO(icoImage{9, 2, 1, buildBitmap(9, 2, 1, []color.NRGBA{red, blue}, func(x, y int) []byte {
			return []byte{byte(x % 2)}
		}, nil)})
		img := decodePNG(t, must(ICOToPNG(data)))
		assert.Equal(t, red, nrgba(img.At(0, 0)))
		assert.Equal(t, blue, nrgba(img.At(1, 1)))
		assert.Equal(t, red, nrgba(img.At(8, 1)))
	})

	t.Run("largest image, png entry", func(t *testing.T) {
		var buf bytes.Buffer
		require.NoError(t, png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 256, 256))))
		small := buildBitmap(16, 16, 32, nil, func(x, y int) []byte { return []byte{0, 0, 0, 255} }, nil)
		data := buildICO(icoImage{16, 16, 32, small}, icoImage{256, 256, 32, buf.Bytes()})
		converted := must(ICOToPNG(data))
		assert.Equal(t, buf.Bytes(), converted, "png entries are kept as is")
	})

	t.Run("invalid", func(t *testing.T) {
		for _, data := range [][]byte{
			[]byte("not an icon"),
			buildICO(icoImage{4, 4, 32, []byte{1, 2, 3}}),
			buildICO(icoImage{4, 4, 32, buildBitmap(4, 4, 32, nil, func(x, y int) []byte { return []byte{0, 0, 0, 0} }, nil)[:60]}),
		} {
			_, err := ICOToPNG(data)
			assert.Error(t, err)
		}
	})
}

func must(data []byte, err error) []byte {
	if err != nil {
		panic(err)
	}
	return data
}

// TestWriteICOFixture writes tests/fixtures/favicon.ico: go test ./image -run TestWriteICOFixture -fixture
func TestWriteICOFixture(t *testing.T) {
	if !*writeFixture {
		t.SkipNow()
	}
	bitmap := func(size int) []byte {
		return buildBitmap(size, size, 32, nil, func(x, y int) []byte {
			if (x/(size/4)+y/(size/4))%2 == 0 {
				return []byte{0xa0, 0x3c, 0x2e, 255}
			}
			return []byte{0xe8, 0xf3, 0xf5, 255}
		}, nil)
	}
	require.NoError(t, writeFile("../tests/fixtures/favicon.ico", buildICO(icoImage{16, 16, 32, bitmap(16)}, icoImage{48, 48, 32, bitmap(48)})))
}
