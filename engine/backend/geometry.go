package backend

import (
	"encoding/hex"
	"fmt"
	"image/color"
	"math"

	"github.com/thoas/picfit/constants"
	imagefile "github.com/thoas/picfit/image"
)

// Focus is a point of the image, as fractions of its width and height.
type Focus struct {
	X float64
	Y float64
}

var gravityFocus = map[string]Focus{
	constants.GravityCenter:    {0.5, 0.5},
	constants.GravityNorth:     {0.5, 0},
	constants.GravitySouth:     {0.5, 1},
	constants.GravityEast:      {1, 0.5},
	constants.GravityWest:      {0, 0.5},
	constants.GravityNorthEast: {1, 0},
	constants.GravityNorthWest: {0, 0},
	constants.GravitySouthEast: {1, 1},
	constants.GravitySouthWest: {0, 1},
}

// focus returns the point a crop is centred on, manual is false when
// the default centre crop (or a detection by libvips) applies.
func (o Options) focus() (f Focus, manual bool) {
	if o.Focus != nil {
		return *o.Focus, true
	}
	if o.Gravity == "" || o.Gravity == constants.GravityCenter {
		return gravityFocus[constants.GravityCenter], false
	}
	if f, ok := gravityFocus[o.Gravity]; ok {
		return f, true
	}
	return gravityFocus[constants.GravityCenter], false
}

// placement returns where an image is placed in a larger canvas, centred by default.
func (o Options) placement() Focus {
	f, _ := o.focus()
	return f
}

// detected reports whether the crop area must be detected by libvips.
func (o Options) detected() bool {
	return o.Focus == nil && (o.Gravity == constants.GravitySmart || o.Gravity == constants.GravityEntropy)
}

// ParseColor parses a RRGGBB or RRGGBBAA hex color, with or without a leading #.
func ParseColor(s string) (color.NRGBA, error) {
	if len(s) > 0 && s[0] == '#' {
		s = s[1:]
	}
	if len(s) != 6 && len(s) != 8 {
		return color.NRGBA{}, fmt.Errorf("invalid color %q, expected RRGGBB or RRGGBBAA", s)
	}
	b, err := hex.DecodeString(s)
	if err != nil {
		return color.NRGBA{}, fmt.Errorf("invalid color %q, expected RRGGBB or RRGGBBAA", s)
	}
	c := color.NRGBA{R: b[0], G: b[1], B: b[2], A: 255}
	if len(b) == 4 {
		c.A = b[3]
	}
	return c, nil
}

// background returns the color of the area added by extend:
// transparent for the formats with an alpha channel, white otherwise.
func (o Options) background() (color.NRGBA, error) {
	if o.Background != "" {
		c, err := ParseColor(o.Background)
		if err != nil {
			return c, err
		}
		if !hasAlpha(o.Format) {
			c.A = 255
		}
		return c, nil
	}
	if hasAlpha(o.Format) {
		return color.NRGBA{}, nil
	}
	return color.NRGBA{R: 255, G: 255, B: 255, A: 255}, nil
}

func hasAlpha(format imagefile.Format) bool {
	return format != imagefile.JPEG && format != imagefile.BMP
}

// coverSize returns the smallest dimensions covering width x height with the source aspect ratio.
func coverSize(srcWidth, srcHeight, width, height int) (int, int) {
	s := math.Max(float64(width)/float64(srcWidth), float64(height)/float64(srcHeight))
	return max(width, int(math.Round(float64(srcWidth)*s))), max(height, int(math.Round(float64(srcHeight)*s)))
}

// cropOffset returns the offset of a target length cropped from a larger one around the focus fraction.
func cropOffset(length, target int, focus float64) int {
	offset := int(math.Round(focus*float64(length) - float64(target)/2))
	return min(max(offset, 0), length-target)
}

// padOffset returns the offset of a length placed in a larger target one at the focus fraction.
func padOffset(length, target int, focus float64) int {
	return int(math.Round(float64(target-length) * focus))
}
