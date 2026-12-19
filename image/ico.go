package image

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
)

var pngSignature = []byte("\x89PNG\r\n\x1a\n")

// IsICO reports whether data starts like an icon (ICO) or a cursor (CUR).
func IsICO(data []byte) bool {
	return len(data) >= 6 && data[0] == 0 && data[1] == 0 && (data[2] == 1 || data[2] == 2) && data[3] == 0 &&
		binary.LittleEndian.Uint16(data[4:6]) > 0
}

type icoEntry struct {
	width, height int
	bitCount      int
	data          []byte
}

// ICOToPNG returns the largest image of an icon, encoded in PNG.
// The images of an icon are PNG images, or bitmaps of 1, 4, 8, 24 or 32 bits per pixel.
func ICOToPNG(data []byte) ([]byte, error) {
	if !IsICO(data) {
		return nil, errors.New("ico: not an icon")
	}
	count := int(binary.LittleEndian.Uint16(data[4:6]))
	if len(data) < 6+16*count {
		return nil, errors.New("ico: truncated directory")
	}

	var best *icoEntry
	for i := range count {
		e := data[6+16*i : 6+16*(i+1)]
		width, height := int(e[0]), int(e[1])
		if width == 0 {
			width = 256
		}
		if height == 0 {
			height = 256
		}
		size, offset := binary.LittleEndian.Uint32(e[8:12]), binary.LittleEndian.Uint32(e[12:16])
		if uint64(offset)+uint64(size) > uint64(len(data)) {
			return nil, fmt.Errorf("ico: image %d is out of the file", i)
		}
		entry := &icoEntry{
			width:    width,
			height:   height,
			bitCount: int(binary.LittleEndian.Uint16(e[6:8])),
			data:     data[offset : offset+size],
		}
		if best == nil || entry.width*entry.height > best.width*best.height ||
			(entry.width*entry.height == best.width*best.height && entry.bitCount > best.bitCount) {
			best = entry
		}
	}

	if bytes.HasPrefix(best.data, pngSignature) {
		return best.data, nil
	}
	img, err := decodeICOBitmap(best.data)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// decodeICOBitmap decodes a bitmap of an icon: a BITMAPINFOHEADER without file header,
// whose height counts the color bitmap and the 1 bit transparency mask which follows it.
func decodeICOBitmap(data []byte) (*image.NRGBA, error) {
	if len(data) < 40 {
		return nil, errors.New("ico: truncated bitmap header")
	}
	headerSize := int(binary.LittleEndian.Uint32(data[0:4]))
	width := int(int32(binary.LittleEndian.Uint32(data[4:8])))
	height := int(int32(binary.LittleEndian.Uint32(data[8:12]))) / 2
	bitCount := int(binary.LittleEndian.Uint16(data[14:16]))
	compression := binary.LittleEndian.Uint32(data[16:20])
	colorsUsed := int(binary.LittleEndian.Uint32(data[32:36]))
	if width <= 0 || height <= 0 || width > 1024 || height > 1024 || headerSize < 40 || headerSize > len(data) {
		return nil, fmt.Errorf("ico: invalid bitmap of %dx%d", width, height)
	}
	// BI_RGB, or BI_BITFIELDS with the usual BGRA masks of 32 bits icons
	if compression != 0 && !(compression == 3 && bitCount == 32) {
		return nil, fmt.Errorf("ico: unsupported bitmap compression %d", compression)
	}

	var palette []color.NRGBA
	offset := headerSize
	if compression == 3 && headerSize == 40 {
		offset += 12 // the color masks follow the header
	}
	switch bitCount {
	case 1, 4, 8:
		if colorsUsed == 0 || colorsUsed > 1<<bitCount {
			colorsUsed = 1 << bitCount
		}
		if len(data) < offset+4*colorsUsed {
			return nil, errors.New("ico: truncated palette")
		}
		for i := range colorsUsed {
			c := data[offset+4*i:]
			palette = append(palette, color.NRGBA{R: c[2], G: c[1], B: c[0], A: 255})
		}
		offset += 4 * colorsUsed
	case 24, 32:
	default:
		return nil, fmt.Errorf("ico: unsupported %d bits per pixel", bitCount)
	}

	stride := (width*bitCount + 31) / 32 * 4
	maskStride := (width + 31) / 32 * 4
	if len(data) < offset+stride*height {
		return nil, errors.New("ico: truncated bitmap")
	}
	pixels := data[offset : offset+stride*height]
	var mask []byte
	if end := offset + stride*height + maskStride*height; len(data) >= end {
		mask = data[offset+stride*height : end]
	}

	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	hasAlpha := false
	for y := range height {
		// rows are stored bottom-up
		row := pixels[(height-1-y)*stride:]
		for x := range width {
			var c color.NRGBA
			switch bitCount {
			case 32:
				c = color.NRGBA{R: row[4*x+2], G: row[4*x+1], B: row[4*x], A: row[4*x+3]}
				hasAlpha = hasAlpha || c.A != 0
			case 24:
				c = color.NRGBA{R: row[3*x+2], G: row[3*x+1], B: row[3*x], A: 255}
			default:
				bit := x * bitCount
				index := int(row[bit/8]>>(8-bitCount-bit%8)) & (1<<bitCount - 1)
				if index < len(palette) {
					c = palette[index]
				}
			}
			img.SetNRGBA(x, y, c)
		}
	}

	// the mask gives the transparency of the bitmaps without alpha channel
	if !hasAlpha {
		for y := range height {
			for x := range width {
				c := img.NRGBAAt(x, y)
				c.A = 255
				if mask != nil && mask[(height-1-y)*maskStride+x/8]&(0x80>>(x%8)) != 0 {
					c.A = 0
				}
				img.SetNRGBA(x, y, c)
			}
		}
	}
	return img, nil
}
