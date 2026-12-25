package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestValidate(t *testing.T) {
	zero, six, ten := 0, 6, 10
	assert.NoError(t, Config{}.Validate())
	assert.NoError(t, Config{FaceDetection: &FaceDetection{Enabled: true, MinScore: 7.5}}.Validate())
	assert.NoError(t, Config{Quality: 80, JpegQuality: 90, WebpQuality: 70, PngCompression: 9, AvifEffort: &zero, WebpEffort: &six}.Validate())

	for name, cfg := range map[string]Config{
		"engine.quality":                  {Quality: 101},
		"engine.jpeg_quality":             {JpegQuality: -1},
		"engine.webp_quality":             {WebpQuality: 101},
		"engine.png_compression":          {PngCompression: 10},
		"engine.avif_effort":              {AvifEffort: &ten},
		"engine.webp_effort":              {WebpEffort: &ten},
		"engine.face_detection.min_score": {FaceDetection: &FaceDetection{Enabled: true, MinScore: -1}},
	} {
		err := cfg.Validate()
		if assert.Error(t, err, name) {
			assert.Contains(t, err.Error(), name)
		}
	}
}
