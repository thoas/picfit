package backend

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDetectFaces(t *testing.T) {
	data, err := os.ReadFile("../../tests/fixtures/schwarzy.jpg")
	require.NoError(t, err)

	faces, err := DetectFaces(data, DefaultFaceMinScore)
	require.NoError(t, err)
	require.Len(t, faces.Faces, 1)
	face := faces.Faces[0]
	assert.InDelta(t, 0.49, face.X, 0.05)
	assert.InDelta(t, 0.49, face.Y, 0.05)
	assert.GreaterOrEqual(t, face.Score, DefaultFaceMinScore)
	assert.InDelta(t, 500.0/357, faces.Ratio, 0.01)

	// the portrait at the right of a white canvas three times wider
	offcenter, err := os.ReadFile("../../tests/fixtures/offcenter.jpg")
	require.NoError(t, err)
	faces, err = DetectFaces(offcenter, DefaultFaceMinScore)
	require.NoError(t, err)
	require.Len(t, faces.Faces, 1)
	assert.InDelta(t, 0.83, faces.Faces[0].X, 0.03, "the face is in the right third")

	faces, err = DetectFaces(data, 100)
	require.NoError(t, err)
	assert.Empty(t, faces.Faces, "no detection is that confident")

	avatar, err := os.ReadFile("../../tests/fixtures/avatar.png")
	require.NoError(t, err)
	faces, err = DetectFaces(avatar, DefaultFaceMinScore)
	require.NoError(t, err)
	assert.Empty(t, faces.Faces)
	_, ok := faces.Focal(100, 100)
	assert.False(t, ok)

	corrupt, err := os.ReadFile("../../tests/fixtures/corrupt.jpg")
	require.NoError(t, err)
	_, err = DetectFaces(corrupt, DefaultFaceMinScore)
	assert.Error(t, err)

	_, err = DetectFaces(nil, DefaultFaceMinScore)
	assert.Error(t, err)
}

func TestFacesFocal(t *testing.T) {
	small := func(x, y float64) Face { return Face{X: x, Y: y, Width: 0.05, Height: 0.1} }

	for _, tt := range []struct {
		name          string
		ratio         float64
		faces         []Face
		width, height int
		want          Focal
	}{
		{"one face", 2, []Face{small(0.8, 0.3)}, 100, 100, Focal{0.8, 0.3}},
		{
			"faces fitting in the crop", 2, []Face{small(0.3, 0.5), small(0.6, 0.5)},
			100, 100, Focal{0.45, 0.5},
		},
		{
			// a square crop keeps half the width of a 2:1 image
			"faces too far apart, the largest kept", 2,
			[]Face{small(0.1, 0.5), {X: 0.9, Y: 0.4, Width: 0.1, Height: 0.2}},
			100, 100, Focal{0.9, 0.4},
		},
		{
			"faces too far apart for a crop of the height", 0.5,
			[]Face{{X: 0.5, Y: 0.1, Width: 0.2, Height: 0.1}, {X: 0.5, Y: 0.9, Width: 0.3, Height: 0.15}},
			100, 100, Focal{0.5, 0.9},
		},
		{
			"without dimensions, nothing is cropped", 2, []Face{small(0.1, 0.5), small(0.9, 0.5)},
			100, 0, Focal{0.5, 0.5},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			focal, ok := (&Faces{Ratio: tt.ratio, Faces: tt.faces}).Focal(tt.width, tt.height)
			require.True(t, ok)
			assert.InDelta(t, tt.want.X, focal.X, 1e-9)
			assert.InDelta(t, tt.want.Y, focal.Y, 1e-9)
		})
	}

	_, ok := (*Faces)(nil).Focal(100, 100)
	assert.False(t, ok)
}

func BenchmarkDetectFaces(b *testing.B) {
	data, err := os.ReadFile("../../tests/fixtures/schwarzy.jpg")
	require.NoError(b, err)
	for b.Loop() {
		if _, err := DetectFaces(data, DefaultFaceMinScore); err != nil {
			b.Fatal(err)
		}
	}
}
