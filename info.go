package picfit

import (
	"bytes"
	"fmt"
	imagepkg "image"
	"net/http"
	"net/url"

	"github.com/gin-gonic/gin"

	"github.com/thoas/picfit/constants"
	"github.com/thoas/picfit/engine/backend"
	"github.com/thoas/picfit/failure"
	"github.com/thoas/picfit/image"
)

// SourceInfo describes a source image.
type SourceInfo struct {
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	Format   string `json:"format"`
	MimeType string `json:"mimetype"`
	// Frames is the number of frames of an animation, 1 for a still image.
	Frames int `json:"frames"`
	// Size is the size of the source in bytes.
	Size int `json:"size"`
	// Faces are the faces of the source, the most confident first, once engine.face_detection is enabled.
	Faces []backend.Face `json:"faces,omitzero"`
}

// Info reads the dimensions, format and number of frames of the source of the request, without processing it.
func (p *Processor) Info(c *gin.Context) (*SourceInfo, error) {
	ctx := c.Request.Context()
	req := sourceRequest{qs: c.MustGet("parameters").(map[string]any)}
	value, err := SourceURL(c)
	if err != nil {
		return nil, invalidParameter(constants.URLBase64ParamName, err.Error())
	}
	if value != "" {
		u, err := url.Parse(value)
		if err != nil {
			return nil, invalidParameter("url", "is not a valid url")
		}
		if err := p.urlPolicy.ValidateURL(u); err != nil {
			return nil, err
		}
		req.url = u
	} else if p.sourceStorage == nil {
		return nil, invalidParameter("url", "is required without a source storage")
	}

	file, _, err := p.source(ctx, req)
	if err != nil {
		return nil, sourceError(ctx, err)
	}
	defer file.Stream.Close()

	if err := p.checkSourceFileSize(file); err != nil {
		return nil, err
	}
	data, err := image.ReadAll(file.Stream)
	if err != nil {
		return nil, sourceError(ctx, err)
	}

	info, err := probeInfo(data)
	if err != nil || p.faceMinScore == 0 {
		return info, err
	}

	if image.IsICO(data) {
		if data, err = image.ICOToPNG(data); err != nil {
			return nil, fmt.Errorf("%w: %w", failure.ErrUnprocessableImage, err)
		}
	}
	faces, err := backend.DetectFaces(data, p.faceMinScore)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", failure.ErrUnprocessableImage, err)
	}
	info.Faces = append([]backend.Face{}, faces.Faces...)
	return info, nil
}

// probeInfo reads the header of the image with libvips, which reads more formats and counts frames,
// or else with Go.
func probeInfo(data []byte) (*SourceInfo, error) {
	info := &SourceInfo{Size: len(data), MimeType: http.DetectContentType(data), Frames: 1}

	if image.IsICO(data) {
		converted, err := image.ICOToPNG(data)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", failure.ErrUnprocessableImage, err)
		}
		config, _, err := imagepkg.DecodeConfig(bytes.NewReader(converted))
		if err != nil {
			return nil, fmt.Errorf("%w: %w", failure.ErrUnprocessableImage, err)
		}
		info.Width, info.Height, info.Format = config.Width, config.Height, "ico"
		return info, nil
	}

	if vipsInfo, err := backend.Probe(data); err == nil {
		info.Width, info.Height, info.Format = vipsInfo.Width, vipsInfo.Height, vipsInfo.Format
		info.Frames = max(vipsInfo.Pages, 1)
		return info, nil
	}

	config, format, err := imagepkg.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", failure.ErrUnprocessableImage, err)
	}
	info.Width, info.Height, info.Format = config.Width, config.Height, format
	return info, nil
}
