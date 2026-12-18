package backend

import (
	"fmt"
	"image"
	"strconv"
	"strings"
)

// Focal is the point of an image to keep in view when a thumbnail crops it,
// from 0 (left, top) to 1 (right, bottom) on each axis.
type Focal struct {
	X float64
	Y float64
}

// Center is the middle of an image, where a thumbnail is cropped by default.
var Center = Focal{X: 0.5, Y: 0.5}

func (f Focal) String() string {
	return fmt.Sprintf("%g,%g", f.X, f.Y)
}

// ParseFocal reads a focal point written "x,y", each from 0 to 1 ("0.3,0.6").
func ParseFocal(value string) (*Focal, error) {
	invalid := fmt.Errorf("parameter \"focal\" must be two numbers from 0 to 1, \"x,y\" (got %q)", value)

	x, y, ok := strings.Cut(value, ",")
	if !ok {
		return nil, invalid
	}

	fx, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
	if err != nil || fx < 0 || fx > 1 {
		return nil, invalid
	}

	fy, err := strconv.ParseFloat(strings.TrimSpace(y), 64)
	if err != nil || fy < 0 || fy > 1 {
		return nil, invalid
	}

	return &Focal{X: fx, Y: fy}, nil
}

// cropBox returns the part of a srcw x srch image a thumbnail of destw x desth
// keeps: the largest one of that shape, as centered on focal as the image
// allows (its edges are never crossed).
func cropBox(srcw, srch, destw, desth int, focal Focal) image.Rectangle {
	if srcw <= 0 || srch <= 0 || destw <= 0 || desth <= 0 {
		return image.Rect(0, 0, max(srcw, 0), max(srch, 0))
	}

	srcratio := float64(srcw) / float64(srch)
	destratio := float64(destw) / float64(desth)

	cropw, croph := srcw, srch
	if srcratio > destratio {
		cropw = min(int((destratio*float64(srch))+0.5), srcw)
	} else {
		croph = min(int((float64(srcw)/destratio)+0.5), srch)
	}

	left := int(clamp(focal.X*float64(srcw)-float64(cropw)/2, 0, float64(srcw-cropw)))
	top := int(clamp(focal.Y*float64(srch)-float64(croph)/2, 0, float64(srch-croph)))

	return image.Rect(left, top, left+cropw, top+croph)
}

func clamp(v, low, high float64) float64 {
	return max(low, min(v, high))
}

// focalOf returns the focal point of options, the center when none is given.
func focalOf(options *Options) Focal {
	if options.Focal == nil {
		return Center
	}
	return *options.Focal
}
