package backend

import (
	"fmt"
	"testing"

	vips "github.com/cshum/vipsgen/v2/vips816"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/thoas/picfit/constants"
	imagefile "github.com/thoas/picfit/image"
)

func TestJpegShrink(t *testing.T) {
	for _, tc := range []struct {
		srcWidth, srcHeight, width, height, shrink int
	}{
		{6000, 4000, 800, 533, 4},
		{6000, 4000, 450, 300, 8},
		{6000, 4000, 3000, 2000, 2},
		{6000, 4000, 3001, 2000, 1},
		{500, 357, 100, 71, 4},
		{500, 357, 600, 400, 1},
		// both dimensions stay above the target: the height limits the shrink
		{6000, 1000, 100, 200, 4},
		{6000, 4000, 0, 200, 1},
	} {
		assert.Equal(t, tc.shrink, jpegShrink(tc.srcWidth, tc.srcHeight, tc.width, tc.height),
			"%dx%d to %dx%d", tc.srcWidth, tc.srcHeight, tc.width, tc.height)
	}
}

// largeJpeg returns schwarzy.jpg upscaled 6 times, so that a thumbnail can be shrunk 8 times on load.
func largeJpeg(t *testing.T, orientation int) []byte {
	t.Helper()
	img, err := vips.NewImageFromBuffer(readFixture(t, "schwarzy.jpg"), nil)
	require.NoError(t, err)
	defer img.Close()
	require.NoError(t, img.Resize(6, nil))
	if orientation > 1 {
		require.NoError(t, img.SetOrientation(orientation))
	}
	data, err := img.JpegsaveBuffer(&vips.JpegsaveBufferOptions{Q: 90, Keep: vips.Ptr(vips.KeepAll)})
	require.NoError(t, err)
	return data
}

func TestVipsFastJpegShrink(t *testing.T) {
	precise := NewVips(0, nil)
	fast := NewVips(0, nil)
	fast.FastJpegShrink = true

	for _, orientation := range []int{1, 6} {
		data := largeJpeg(t, orientation)
		for _, tc := range []struct {
			name string
			fn   backendFunc
			opts Options
		}{
			{"resize", resizeFunc, Options{Width: 300}},
			{"resize both", resizeFunc, Options{Width: 300, Height: 100}},
			{"thumbnail", thumbnailFunc, Options{Width: 200, Height: 200}},
			{"thumbnail smart", thumbnailFunc, Options{Width: 200, Height: 120, Gravity: constants.GravitySmart}},
			{"thumbnail focal", thumbnailFunc, Options{Width: 150, Height: 150, Focal: &Focal{X: 0.2, Y: 0.7}}},
			{"fit", fitFunc, Options{Width: 250, Height: 250}},
			{"fit extend", fitFunc, Options{Width: 250, Height: 250, Extend: true}},
		} {
			t.Run(fmt.Sprintf("%s orientation %d", tc.name, orientation), func(t *testing.T) {
				tc.opts.Format = imagefile.PNG
				expected := run(t, precise, tc.fn, data, tc.opts)
				actual := run(t, fast, tc.fn, data, tc.opts)

				expectedConfig, _ := decodeConfig(t, expected)
				actualConfig, _ := decodeConfig(t, actual)
				assert.Equal(t, expectedConfig.Width, actualConfig.Width)
				assert.Equal(t, expectedConfig.Height, actualConfig.Height)

				// the shrink-on-load filters differ: the same image, not the same pixels.
				// On photos, both are as close to a Lanczos reference (SSIM 0.996 or more).
				mean, far := pixelDiff(t, expected, actual)
				assert.Less(t, mean, 12.0, "mean difference")
				assert.Less(t, far, 0.05, "pixels far apart")
			})
		}
	}
}

func TestVipsFastJpegShrinkOtherFormats(t *testing.T) {
	// only JPEG sources are shrunk on load, the others give the same output
	precise := NewVips(0, nil)
	fast := NewVips(0, nil)
	fast.FastJpegShrink = true
	opts := Options{Width: 100, Format: imagefile.PNG}
	assert.Equal(t, run(t, precise, resizeFunc, readFixture(t, "avatar.png"), opts),
		run(t, fast, resizeFunc, readFixture(t, "avatar.png"), opts))
}
