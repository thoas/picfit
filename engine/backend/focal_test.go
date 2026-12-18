package backend

import (
	"bytes"
	"image"
	_ "image/png"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	imagefile "github.com/thoas/picfit/image"
)

func TestParseFocal(t *testing.T) {
	focal, err := ParseFocal("0.25,0.6")
	require.NoError(t, err)
	assert.Equal(t, Focal{X: 0.25, Y: 0.6}, *focal)

	focal, err = ParseFocal("0, 1")
	require.NoError(t, err)
	assert.Equal(t, Focal{X: 0, Y: 1}, *focal)

	for _, value := range []string{"", "0.5", "a,b", "1.5,0.5", "0.5,-0.1", "0.5,0.5,0.5"} {
		_, err := ParseFocal(value)
		assert.Error(t, err, value)
	}
}

func TestCropBox(t *testing.T) {
	// The center: the crop thumbnails always made.
	assert.Equal(t, image.Rect(100, 0, 700, 600), cropBox(800, 600, 100, 100, Center))
	assert.Equal(t, image.Rect(0, 75, 800, 525), cropBox(800, 600, 400, 225, Center))

	// Around the focal point, never past an edge.
	assert.Equal(t, image.Rect(0, 0, 600, 600), cropBox(800, 600, 100, 100, Focal{X: 0.1, Y: 0.5}))
	assert.Equal(t, image.Rect(200, 0, 800, 600), cropBox(800, 600, 100, 100, Focal{X: 1, Y: 0}))
	assert.Equal(t, image.Rect(50, 0, 650, 600), cropBox(800, 600, 100, 100, Focal{X: 0.4375, Y: 0.5}))
	assert.Equal(t, image.Rect(0, 150, 800, 600), cropBox(800, 600, 400, 225, Focal{X: 0.5, Y: 0.9}))

	// Already of that shape: the whole image.
	assert.Equal(t, image.Rect(0, 0, 800, 600), cropBox(800, 600, 400, 300, Focal{X: 0, Y: 0}))
}

// A thumbnail keeps the part of the image around its focal point. The
// quadrant fixture (40x20) is red in its top-left 20x10, blue elsewhere: a
// 10x10 thumbnail is red in its top-left at its center, red along its whole
// top at its left (x=0.1), and blue at its right (x=0.9).
func TestThumbnailFocal(t *testing.T) {
	data := quadrant(t)
	backends := map[string]Backend{"goimage": &GoImage{}, "vips": NewVips(0, nil)}

	cases := []struct {
		focal       *Focal
		left, right bool
	}{
		{nil, true, false},
		{&Focal{X: 0.1, Y: 0.1}, true, true},
		{&Focal{X: 0.9, Y: 0.5}, false, false},
	}

	for name, b := range backends {
		for _, c := range cases {
			opts := Options{Width: 10, Height: 10, Upscale: true, Format: imagefile.PNG, Focal: c.focal}
			out := run(t, b, thumbnailFunc, data, opts)

			img, _, err := image.Decode(bytes.NewReader(out))
			require.NoError(t, err)
			assert.Equal(t, image.Rect(0, 0, 10, 10), img.Bounds(), "%s %v", name, c.focal)
			assert.Equal(t, c.left, isRed(img, 1, 1), "%s %v top-left", name, c.focal)
			assert.Equal(t, c.right, isRed(img, 8, 1), "%s %v top-right", name, c.focal)
		}
	}
}

func isRed(img image.Image, x, y int) bool {
	r, _, b, _ := img.At(x, y).RGBA()
	return r > b
}
