package backend

import (
	"bytes"
	"context"
	stdimage "image"
	_ "image/gif"
	_ "image/jpeg"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/thoas/picfit/constants"
	imagefile "github.com/thoas/picfit/image"
)

func probe(t *testing.T, data []byte) ImageInfo {
	t.Helper()
	info, err := Probe(data)
	require.NoError(t, err)
	return info
}

func decodeImage(t *testing.T, data []byte) stdimage.Image {
	t.Helper()
	img, _, err := stdimage.Decode(bytes.NewReader(data))
	require.NoError(t, err)
	return img
}

// allowUntrustedFormats enables the svg and jxl formats for the test.
func allowUntrustedFormats(t *testing.T) {
	t.Helper()
	require.NoError(t, AllowVipsFormats([]string{"svg", "jxl"}))
	t.Cleanup(func() { require.NoError(t, setVipsFormatsBlocked([]string{"svg", "jxl"}, true)) })
}

func TestVipsUntrustedFormatsBlockedByDefault(t *testing.T) {
	vipsBackend := NewVips(0, nil)
	for _, fixture := range []string{"schwarzy.jxl", "logo.svg"} {
		t.Run(fixture, func(t *testing.T) {
			err := vipsBackend.Resize(context.Background(), &bytes.Buffer{}, newTestFile(readFixture(t, fixture)), &Options{Width: 80, Format: imagefile.JPEG})
			assert.ErrorIs(t, err, MethodNotImplementedError)
		})
	}
	err := NewVips(0, nil).Resize(context.Background(), &bytes.Buffer{}, newTestFile(readFixture(t, "schwarzy.jpg")), &Options{Width: 80, Format: imagefile.JXL})
	assert.ErrorIs(t, err, MethodNotImplementedError, "jxl output")
	assert.Error(t, AllowVipsFormats([]string{"magick"}))
}

func TestVipsNewSourceFormats(t *testing.T) {
	vipsBackend := NewVips(0, nil)
	allowUntrustedFormats(t)

	for _, fixture := range []string{"schwarzy.heic", "schwarzy.jxl", "schwarzy.tiff", "logo.svg"} {
		t.Run(fixture, func(t *testing.T) {
			data := readFixture(t, fixture)
			out := run(t, vipsBackend, resizeFunc, data, Options{Width: 80, Upscale: true, Format: imagefile.JPEG, Quality: 85})
			cfg, format := decodeConfig(t, out)
			assert.Equal(t, "jpeg", format)
			assert.Equal(t, 80, cfg.Width)
		})
	}
}

func TestGoImageHandsOverUnknownSources(t *testing.T) {
	goimage := &GoImage{}

	for _, fixture := range []string{"schwarzy.heic", "schwarzy.jxl", "logo.svg"} {
		t.Run(fixture, func(t *testing.T) {
			data := readFixture(t, fixture)
			file := newTestFile(data)
			err := goimage.Resize(context.Background(), &bytes.Buffer{}, file, &Options{Width: 80, Format: imagefile.JPEG})
			assert.ErrorIs(t, err, MethodNotImplementedError)

			rest := &bytes.Buffer{}
			_, err = rest.ReadFrom(file.Stream)
			require.NoError(t, err)
			assert.Equal(t, data, rest.Bytes(), "the next backend must get the full stream")
		})
	}
}

func TestVipsJXLOutput(t *testing.T) {
	allowUntrustedFormats(t)
	out := run(t, NewVips(0, nil), resizeFunc, readFixture(t, "schwarzy.jpg"), Options{Width: 60, Upscale: true, Format: imagefile.JXL, Quality: 80})
	info := probe(t, out)
	assert.Equal(t, "jxl", info.Format)
	assert.Equal(t, 60, info.Width)
}

func TestVipsAnimated(t *testing.T) {
	vipsBackend := NewVips(0, nil)
	gifFrames := probe(t, readFixture(t, "giphy.gif")).Pages
	require.Greater(t, gifFrames, 1)

	tests := []struct {
		name    string
		fixture string
		fn      backendFunc
		opts    Options
		format  string
		width   int
		height  int
		frames  int
	}{
		{"gif resize to gif", "giphy.gif", resizeFunc, Options{Width: 100, Upscale: true, Format: imagefile.GIF}, "gif", 100, 75, gifFrames},
		{"gif thumbnail to webp", "giphy.gif", thumbnailFunc, Options{Width: 50, Height: 50, Upscale: true, Format: imagefile.WEBP}, "webp", 50, 50, gifFrames},
		{"gif thumbnail with gravity", "giphy.gif", thumbnailFunc, Options{Width: 40, Height: 20, Upscale: true, Format: imagefile.GIF, Gravity: constants.GravitySouth}, "gif", 40, 20, gifFrames},
		{"gif smart thumbnail keeps the first frame", "giphy.gif", thumbnailFunc, Options{Width: 50, Height: 50, Upscale: true, Format: imagefile.GIF, Gravity: constants.GravitySmart}, "gif", 50, 50, 1},
		{"webp fit to webp", "giphy.webp", fitFunc, Options{Width: 40, Height: 40, Upscale: true, Format: imagefile.WEBP}, "webp", 40, 30, 37},
		{"gif without dimensions", "giphy.gif", resizeFunc, Options{Format: imagefile.GIF}, "gif", 400, 300, gifFrames},
		{"gif to png keeps the first frame", "giphy.gif", resizeFunc, Options{Width: 100, Upscale: true, Format: imagefile.PNG}, "png", 100, 75, 1},
		{"extend keeps the first frame", "giphy.gif", fitFunc, Options{Width: 100, Height: 100, Extend: true, Format: imagefile.GIF}, "gif", 100, 100, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			info := probe(t, run(t, vipsBackend, tt.fn, readFixture(t, tt.fixture), tt.opts))
			assert.Equal(t, tt.format, info.Format)
			assert.Equal(t, tt.width, info.Width, "width")
			assert.Equal(t, tt.height, info.Height, "page height")
			assert.Equal(t, tt.frames, info.Pages, "frames")
		})
	}
}

func TestGravity(t *testing.T) {
	backends := map[string]Backend{"vips": NewVips(0, nil), "goimage": &GoImage{}}

	// quadrant is 40x20 with a red top-left 20x10 corner: a 10x10 thumbnail
	// covers 20x10 then keeps the left half (red on top) or the right one (blue)
	tests := []struct {
		name string
		opts Options
		red  bool
	}{
		{"west", Options{Gravity: constants.GravityWest}, true},
		{"northwest", Options{Gravity: constants.GravityNorthWest}, true},
		{"east", Options{Gravity: constants.GravityEast}, false},
		{"focal left", Options{Focal: &Focal{X: 0, Y: 0.5}}, true},
		{"focal right", Options{Focal: &Focal{X: 1, Y: 0.5}}, false},
		{"focal takes precedence over gravity", Options{Gravity: constants.GravityWest, Focal: &Focal{X: 1, Y: 0}}, false},
	}
	for name, b := range backends {
		for _, tt := range tests {
			t.Run(name+"/"+tt.name, func(t *testing.T) {
				opts := tt.opts
				opts.Width, opts.Height, opts.Upscale, opts.Format = 10, 10, true, imagefile.PNG
				out := run(t, b, thumbnailFunc, quadrant(t), opts)
				cfg, _ := decodeConfig(t, out)
				assert.Equal(t, 10, cfg.Width)
				assert.Equal(t, 10, cfg.Height)
				r, _, bl, _ := decodeImage(t, out).At(1, 1).RGBA()
				assert.Equal(t, tt.red, r > bl, "red top-left pixel")
			})
		}
	}
}

func TestSmartGravity(t *testing.T) {
	for _, gravity := range []string{constants.GravitySmart, constants.GravityEntropy} {
		t.Run(gravity, func(t *testing.T) {
			opts := Options{Width: 100, Height: 100, Upscale: true, Format: imagefile.JPEG, Gravity: gravity}
			cfg, _ := decodeConfig(t, run(t, NewVips(0, nil), thumbnailFunc, readFixture(t, "schwarzy.jpg"), opts))
			assert.Equal(t, 100, cfg.Width)
			assert.Equal(t, 100, cfg.Height)

			err := (&GoImage{}).Thumbnail(context.Background(), &bytes.Buffer{}, newTestFile(readFixture(t, "schwarzy.jpg")), &opts)
			assert.ErrorIs(t, err, MethodNotImplementedError)
		})
	}
}

func TestExtend(t *testing.T) {
	backends := map[string]Backend{"vips": NewVips(0, nil), "goimage": &GoImage{}}

	for name, b := range backends {
		t.Run(name+"/background color", func(t *testing.T) {
			// 40x20 fitted in 30x30 is 30x15, centred with 7 or 8 rows of padding
			out := run(t, b, fitFunc, quadrant(t), Options{Width: 30, Height: 30, Extend: true, Background: "00ff00", Format: imagefile.PNG})
			img := decodeImage(t, out)
			assert.Equal(t, stdimage.Rect(0, 0, 30, 30), img.Bounds())
			r, g, bl, a := img.At(15, 1).RGBA()
			assert.Equal(t, [4]uint32{0, 0xffff, 0, 0xffff}, [4]uint32{r, g, bl, a}, "padding")
			r, _, bl, _ = img.At(25, 15).RGBA()
			assert.Greater(t, bl, r, "image")
		})

		t.Run(name+"/transparent by default", func(t *testing.T) {
			out := run(t, b, fitFunc, quadrant(t), Options{Width: 30, Height: 30, Extend: true, Format: imagefile.PNG})
			_, _, _, a := decodeImage(t, out).At(15, 1).RGBA()
			assert.Zero(t, a)
		})

		t.Run(name+"/white for jpeg", func(t *testing.T) {
			out := run(t, b, fitFunc, quadrant(t), Options{Width: 30, Height: 30, Extend: true, Format: imagefile.JPEG, Quality: 95})
			r, g, bl, _ := decodeImage(t, out).At(15, 1).RGBA()
			assert.Greater(t, min(r, g, bl), uint32(0xf000))
		})

		t.Run(name+"/gravity north", func(t *testing.T) {
			out := run(t, b, fitFunc, quadrant(t), Options{Width: 30, Height: 30, Extend: true, Gravity: constants.GravityNorth, Background: "00ff00", Format: imagefile.PNG})
			img := decodeImage(t, out)
			r, _, _, _ := img.At(1, 1).RGBA()
			assert.Greater(t, r, uint32(0x8000), "the red corner is at the top")
			_, g, _, _ := img.At(15, 28).RGBA()
			assert.Equal(t, uint32(0xffff), g, "the padding is at the bottom")
		})

		t.Run(name+"/smaller source is not upscaled", func(t *testing.T) {
			out := run(t, b, fitFunc, quadrant(t), Options{Width: 100, Height: 50, Extend: true, Upscale: true, Format: imagefile.PNG})
			img := decodeImage(t, out)
			assert.Equal(t, stdimage.Rect(0, 0, 100, 50), img.Bounds())
			_, _, _, a := img.At(1, 1).RGBA()
			assert.Zero(t, a)
		})
	}
}

func TestParseColor(t *testing.T) {
	c, err := ParseColor("#ff8000")
	require.NoError(t, err)
	assert.Equal(t, [4]uint8{255, 128, 0, 255}, [4]uint8{c.R, c.G, c.B, c.A})

	c, err = ParseColor("00000080")
	require.NoError(t, err)
	assert.Equal(t, uint8(0x80), c.A)

	for _, invalid := range []string{"", "fff", "gggggg", "ff00ff0"} {
		_, err := ParseColor(invalid)
		assert.Error(t, err, invalid)
	}
}
