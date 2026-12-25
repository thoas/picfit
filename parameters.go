package picfit

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/mholt/binding"
	"github.com/pkg/errors"
	"github.com/ulule/gostorages"

	"github.com/thoas/picfit/constants"
	"github.com/thoas/picfit/engine"
	"github.com/thoas/picfit/engine/backend"
	"github.com/thoas/picfit/failure"
	"github.com/thoas/picfit/image"
)

const (
	defaultDegree  = 90
	defaultHeight  = 0
	defaultUpscale = true
	defaultWidth   = 0
	maxDPR         = 5
	// maxOutputDimension is the largest width or height of a generated image: an unbounded
	// size, upscaled by default, would let a single request allocate gigabytes.
	maxOutputDimension = 16384
)

var formats = map[string]image.Format{
	"avif": image.AVIF,
	"bmp":  image.BMP,
	"gif":  image.GIF,
	"jpeg": image.JPEG,
	"jpg":  image.JPEG,
	"jxl":  image.JXL,
	"png":  image.PNG,
	"tiff": image.TIFF,
	"webp": image.WEBP,
}

type Parameters struct {
	output     *image.ImageFile
	operations []engine.EngineOperation
}

// newParameters returns Parameters for engine.
func (p *Processor) NewParameters(ctx context.Context, input *image.ImageFile, qs map[string]any) (*Parameters, error) {
	format, ok := qs["fmt"].(string)
	filepath := input.Filepath

	if ok {
		if _, ok := engine.ContentTypes[format]; !ok {
			return nil, invalidParameter(constants.FormatParamName, fmt.Sprintf("unknown format %q", format))
		}

	}

	if format == "" && p.engine.Format != "" {
		format = p.engine.Format
	}

	if format == "" {
		format = input.Format()
	}

	// sources picfit cannot write back (svg, heic, tiff...) use the default format
	if _, ok := engine.ContentTypes[format]; !ok {
		format = p.engine.DefaultFormat
	}

	if format != input.Format() {
		index := len(filepath) - len(input.Format())

		filepath = filepath[:index] + format

		if contentType, ok := engine.ContentTypes[format]; ok {
			input.Headers["Content-Type"] = contentType
		}
	}

	output := &image.ImageFile{
		Stream:   input.Stream,
		Key:      input.Key,
		Headers:  input.Headers,
		Filepath: filepath,
	}

	var operations []engine.EngineOperation

	op, ok := qs["op"].(string)
	if ok {
		operation := engine.Operation(op)
		opts, err := p.newBackendOptionsFromParameters(operation, qs, format)
		if err != nil {
			return nil, err
		}

		opts.Format = formats[format]
		operations = append(operations, engine.EngineOperation{
			Options:   opts,
			Operation: operation,
		})
	}

	ops, ok := qs["op"].([]string)
	if ok {
		for i := range ops {
			var err error
			engineOperation := &engine.EngineOperation{}
			operation, k := engine.Operations[ops[i]]
			if k {
				engineOperation.Operation = operation
				engineOperation.Options, err = p.newBackendOptionsFromParameters(operation, qs, format)
				if err != nil {
					return nil, err
				}
			} else {
				engineOperation, err = p.newEngineOperationFromQuery(ctx, ops[i], format)
				if err != nil {
					return nil, err
				}
			}

			if engineOperation != nil {
				engineOperation.Options.Format = formats[format]
				operations = append(operations, *engineOperation)
			}
		}
	}

	return &Parameters{
		output:     output,
		operations: operations,
	}, nil
}

// NewEngineOperationFromQuery returns the operation of op, such as "op:resize w:100", with the quality of engine.quality by default.
func (p *Processor) NewEngineOperationFromQuery(ctx context.Context, op string) (*engine.EngineOperation, error) {
	return p.newEngineOperationFromQuery(ctx, op, "")
}

// newEngineOperationFromQuery returns the operation of op, format is the output format, which sets the default quality.
func (p *Processor) newEngineOperationFromQuery(ctx context.Context, op string, format string) (*engine.EngineOperation, error) {
	params := make(map[string]any)
	var imagePaths []string
	for p := range strings.SplitSeq(op, " ") {
		l := strings.Split(p, ":")
		if len(l) > 1 {
			if l[0] == "path" {
				imagePaths = append(imagePaths, l[1])
			} else {
				params[l[0]] = l[1]
			}
		}
	}

	op, ok := params["op"].(string)
	if !ok {
		return nil, nil
	}

	operation := engine.Operation(op)
	opts, err := p.newBackendOptionsFromParameters(operation, params, format)
	if err != nil {
		return nil, err
	}

	for i := range imagePaths {
		if _, err := p.sourceStorage.Stat(ctx, imagePaths[i]); errors.Is(err, gostorages.ErrNotExist) {
			return nil, errors.Wrapf(failure.ErrFileNotExists, "file does not exist: %s", imagePaths[i])
		}

		file, err := image.FromStorage(ctx, p.sourceStorage, imagePaths[i])
		if err != nil {
			return nil, errors.Wrapf(err, "unable to load file from storage: %s", imagePaths[i])
		}
		opts.Images = append(opts.Images, *file)
	}

	return &engine.EngineOperation{
		Options:   opts,
		Operation: operation,
	}, nil
}

// newBackendOptionsFromParameters returns the options of operation, format is the output format, which sets the default quality.
func (p *Processor) newBackendOptionsFromParameters(operation engine.Operation, qs map[string]any, format string) (*backend.Options, error) {
	var (
		err     error
		quality = p.engine.Quality(format)
		upscale = defaultUpscale
		height  = defaultHeight
		width   = defaultWidth
		degree  = defaultDegree
	)

	q, ok := qs["q"].(string)
	if ok {
		quality, err = strconv.Atoi(q)
		if err != nil || quality < 0 || quality > 100 {
			return nil, invalidParameter("q", failure.ErrQuality.Error())
		}
	}

	position, ok := qs["pos"].(string)
	if !ok && operation == engine.Flip {
		return nil, invalidParameter("pos", "required by the flip operation")
	}

	stick, ok := qs["stick"].(string)
	if ok {
		if !slices.Contains(constants.StickPositions, stick) {
			return nil, invalidParameter("stick", fmt.Sprintf("available values are: %v", constants.StickPositions))
		}
	}

	color, _ := qs["color"].(string)

	if deg, ok := qs["deg"].(string); ok {
		degree, err = strconv.Atoi(deg)
		if err != nil {
			return nil, invalidParameter("deg", "should be an integer")
		}
	}

	if up, ok := qs["upscale"].(string); ok {
		upscale, err = strconv.ParseBool(up)
		if err != nil {
			return nil, invalidParameter("upscale", "should be a boolean")
		}
	}

	if w, ok := qs["w"].(string); ok {
		width, err = strconv.Atoi(w)
		if err != nil || width < 0 {
			return nil, invalidParameter("w", "should be a positive integer")
		}
	}

	if h, ok := qs["h"].(string); ok {
		height, err = strconv.Atoi(h)
		if err != nil || height < 0 {
			return nil, invalidParameter("h", "should be a positive integer")
		}
	}

	var focal *backend.Focal
	if f, ok := qs[constants.FocalParamName].(string); ok {
		focal, err = backend.ParseFocal(f)
		if err != nil {
			return nil, invalidParameter(constants.FocalParamName, err.Error())
		}
	}

	filter, ok := qs["filter"].(string)
	if ok && !slices.Contains(constants.Filters, filter) {
		return nil, invalidParameter("filter", fmt.Sprintf("available values are: %v", constants.Filters))
	}

	gravity, ok := qs["gravity"].(string)
	if ok && !slices.Contains(constants.Gravities, gravity) {
		return nil, invalidParameter("gravity", fmt.Sprintf("available values are: %v", constants.Gravities))
	}
	if gravity == constants.GravityFace && p.faceMinScore == 0 {
		return nil, invalidParameter("gravity", "face requires engine.face_detection to be enabled")
	}

	var extend bool
	if e, ok := qs["extend"].(string); ok {
		extend, err = strconv.ParseBool(e)
		if err != nil {
			return nil, invalidParameter("extend", "should be a boolean")
		}
	}

	background, ok := qs["bg"].(string)
	if ok {
		if _, err := backend.ParseColor(background); err != nil {
			return nil, invalidParameter("bg", err.Error())
		}
	}

	if d, ok := qs["dpr"].(string); ok {
		dpr, err := parseDPR(d)
		if err != nil {
			return nil, err
		}
		width = int(math.Round(float64(width) * dpr))
		height = int(math.Round(float64(height) * dpr))
	}

	if err := p.checkOutputSize(width, height); err != nil {
		return nil, err
	}

	return &backend.Options{
		Background: background,
		Color:      color,
		Degree:     degree,
		Extend:     extend,
		Filter:     filter,
		Focal:      focal,
		Gravity:    gravity,
		Height:     height,
		Position:   position,
		Quality:    quality,
		Stick:      stick,
		Upscale:    upscale,
		Width:      width,
	}, nil
}

// parseDPR parses the device pixel ratio which multiplies the requested dimensions.
// checkOutputSize refuses a requested size beyond maxOutputDimension, or beyond the limits of
// the sources (options.max_image_dimensions, options.max_image_pixels) when they are set.
func (p *Processor) checkOutputSize(width, height int) error {
	if width > maxOutputDimension {
		return invalidParameter("w", fmt.Sprintf("should be lower or equal to %d", maxOutputDimension))
	}
	if height > maxOutputDimension {
		return invalidParameter("h", fmt.Sprintf("should be lower or equal to %d", maxOutputDimension))
	}
	if p.maxImageDimensions != nil {
		if maxWidth := p.maxImageDimensions.Width; maxWidth > 0 && width > maxWidth {
			return invalidParameter("w", fmt.Sprintf("should be lower or equal to %d", maxWidth))
		}
		if maxHeight := p.maxImageDimensions.Height; maxHeight > 0 && height > maxHeight {
			return invalidParameter("h", fmt.Sprintf("should be lower or equal to %d", maxHeight))
		}
	}
	if pixels := int64(width) * int64(height); p.maxImagePixels > 0 && pixels > p.maxImagePixels {
		return invalidParameter("w", fmt.Sprintf("the requested size has more than %d pixels", p.maxImagePixels))
	}
	return nil
}

func parseDPR(value string) (float64, error) {
	dpr, err := strconv.ParseFloat(value, 64)
	if err != nil || math.IsNaN(dpr) || dpr <= 0 || dpr > maxDPR {
		return 0, invalidParameter("dpr", fmt.Sprintf("should be a number greater than 0 and lower or equal to %d", maxDPR))
	}
	return dpr, nil
}

// invalidParameter is answered with a 400 Bad Request.
func invalidParameter(name, message string) error {
	return binding.Errors{binding.NewError([]string{name}, "invalid parameter", fmt.Sprintf("%s: %s", name, message))}
}
