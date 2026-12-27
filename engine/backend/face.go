package backend

import (
	"math"
	"slices"
	"sort"
	"sync"

	vips "github.com/cshum/vipsgen/v2/vips816"
	pigo "github.com/esimov/pigo/pkg"
	"github.com/pkg/errors"
)

const (
	// faceDetectionSize is the largest side of the copy of the source faces are detected on:
	// large enough for a face of a twentieth of the image, small enough for a few milliseconds.
	faceDetectionSize = 512
	// faceMinSize is the smallest face detected, in pixels of that copy.
	faceMinSize = 20
	// faceIoU is the overlap above which two detections are the same face.
	faceIoU = 0.2
	// DefaultFaceMinScore is the confidence below which a detection is not a face.
	DefaultFaceMinScore = 5.0
)

var (
	faceClassifierOnce sync.Once
	faceClassifier     *pigo.Pigo
)

// Face is a face detected in an image, upright: its center and its size are
// fractions of the width and the height of the image, from 0 to 1.
type Face struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	// Score is the confidence of the detection, DefaultFaceMinScore and above.
	Score float64 `json:"score"`
}

// Faces are the faces detected in an image.
type Faces struct {
	// Ratio is the width of the upright image divided by its height.
	Ratio float64
	Faces []Face
}

// DetectFaces returns the faces of the upright image data (its first frame for
// an animation) whose score is at least minScore, the most confident first.
func DetectFaces(data []byte, minScore float64) (*Faces, error) {
	pixels, width, height, err := grayscale(data, faceDetectionSize)
	if err != nil {
		return nil, err
	}

	faceClassifierOnce.Do(func() {
		faceClassifier = pigo.UnpackCascade()
	})

	params := &pigo.CascadeParams{
		MinSize:     faceMinSize,
		MaxSize:     min(width, height),
		ShiftFactor: 0.1,
		ScaleFactor: 1.1,
		ImageParams: pigo.ImageParams{Pixels: pixels, Rows: height, Cols: width, Dim: width},
	}
	detections := faceClassifier.ClusterDetections(faceClassifier.RunClassifier(params, 0), faceIoU)

	sort.SliceStable(detections, func(i, j int) bool { return detections[i].Q > detections[j].Q })

	faces := &Faces{Ratio: float64(width) / float64(height)}
	for _, d := range detections {
		if float64(d.Q) < minScore {
			continue
		}
		face := Face{
			X:      float64(d.Col) / float64(width),
			Y:      float64(d.Row) / float64(height),
			Width:  float64(d.Scale) / float64(width),
			Height: float64(d.Scale) / float64(height),
			Score:  math.Round(float64(d.Q)*100) / 100,
		}
		// the clusters of a face at different scales can remain apart:
		// a face centered in a more confident one is the same face
		if !slices.ContainsFunc(faces.Faces, func(kept Face) bool { return kept.contains(face) || face.contains(kept) }) {
			faces.Faces = append(faces.Faces, face)
		}
	}

	return faces, nil
}

// grayscale returns the pixels of the upright image data, reduced to fit in
// size x size, one byte per pixel.
func grayscale(data []byte, size int) ([]uint8, int, int, error) {
	startVips(0, nil)

	// vipsgen panics on an empty buffer.
	if len(data) == 0 {
		return nil, 0, 0, errors.New("empty image")
	}

	image, err := vips.NewThumbnailBuffer(data, size, &vips.ThumbnailBufferOptions{
		Height:       size,
		Size:         vips.SizeDown,
		FailOn:       vips.FailOnError,
		OptionString: "fail_on=error",
	})
	if err != nil {
		return nil, 0, 0, errors.WithStack(err)
	}
	defer image.Close()

	if image.HasAlpha() {
		// transparent areas are white, as displayed on most pages
		if err := image.Flatten(&vips.FlattenOptions{Background: []float64{255, 255, 255}}); err != nil {
			return nil, 0, 0, errors.WithStack(err)
		}
	}
	if err := image.Colourspace(vips.InterpretationBW, nil); err != nil {
		return nil, 0, 0, errors.WithStack(err)
	}
	if image.BandFormat() != vips.BandFormatUchar {
		if err := image.Cast(vips.BandFormatUchar, nil); err != nil {
			return nil, 0, 0, errors.WithStack(err)
		}
	}
	if image.Bands() > 1 {
		if err := image.ExtractBand(0, nil); err != nil {
			return nil, 0, 0, errors.WithStack(err)
		}
	}

	pixels, err := image.WriteToMemory()
	if err != nil {
		return nil, 0, 0, errors.WithStack(err)
	}
	width, height := image.Width(), image.Height()
	if len(pixels) != width*height {
		return nil, 0, 0, errors.Errorf("unexpected grayscale size: %d bytes for %dx%d", len(pixels), width, height)
	}
	return pixels, width, height, nil
}

// Focal returns the point a thumbnail of width x height centers on to keep
// the faces in view: the center of all the faces when they fit in the crop,
// else of as many of the largest ones as fit, at least the largest. ok is
// false without faces.
func (f *Faces) Focal(width, height int) (focal Focal, ok bool) {
	if f == nil || len(f.Faces) == 0 {
		return Center, false
	}

	// the part of the image kept by the crop, in fractions of its sides
	cropw, croph := 1.0, 1.0
	if width > 0 && height > 0 {
		destratio := float64(width) / float64(height)
		if f.Ratio > destratio {
			cropw = destratio / f.Ratio
		} else {
			croph = f.Ratio / destratio
		}
	}

	faces := make([]Face, len(f.Faces))
	copy(faces, f.Faces)
	sort.SliceStable(faces, func(i, j int) bool { return faces[i].Width > faces[j].Width })

	left, top, right, bottom := faces[0].bounds()
	for _, face := range faces[1:] {
		l, t, r, b := face.bounds()
		l, t, r, b = min(l, left), min(t, top), max(r, right), max(b, bottom)
		if r-l > cropw || b-t > croph {
			continue
		}
		left, top, right, bottom = l, t, r, b
	}

	return Focal{X: clamp((left+right)/2, 0, 1), Y: clamp((top+bottom)/2, 0, 1)}, true
}

// contains tells whether the center of other is in f.
func (f Face) contains(other Face) bool {
	left, top, right, bottom := f.bounds()
	return other.X >= left && other.X <= right && other.Y >= top && other.Y <= bottom
}

func (f Face) bounds() (left, top, right, bottom float64) {
	return f.X - f.Width/2, f.Y - f.Height/2, f.X + f.Width/2, f.Y + f.Height/2
}
