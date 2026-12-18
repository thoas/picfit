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
			return nil, fmt.Errorf("Unknown format %s", format)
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
		opts, err := p.newBackendOptionsFromParameters(operation, qs)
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
				engineOperation.Options, err = p.newBackendOptionsFromParameters(operation, qs)
				if err != nil {
					return nil, err
				}
			} else {
				engineOperation, err = p.NewEngineOperationFromQuery(ctx, ops[i])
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

func (p Processor) NewEngineOperationFromQuery(ctx context.Context, op string) (*engine.EngineOperation, error) {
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
	opts, err := p.newBackendOptionsFromParameters(operation, params)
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

func (p Processor) newBackendOptionsFromParameters(operation engine.Operation, qs map[string]any) (*backend.Options, error) {
	var (
		err     error
		quality = p.engine.DefaultQuality
		upscale = defaultUpscale
		height  = defaultHeight
		width   = defaultWidth
		degree  = defaultDegree
	)

	q, ok := qs["q"].(string)
	if ok {
		quality, err = strconv.Atoi(q)
		if err != nil {
			return nil, err
		}

		if quality > 100 {
			return nil, failure.ErrQuality
		}
	}

	position, ok := qs["pos"].(string)
	if !ok && operation == engine.Flip {
		return nil, fmt.Errorf("Parameter \"pos\" not found in query string")
	}

	stick, ok := qs["stick"].(string)
	if ok {
		if !slices.Contains(constants.StickPositions, stick) {
			return nil, fmt.Errorf("parameter \"stick\" has wrong value. Available values are: %v", constants.StickPositions)
		}
	}

	color, _ := qs["color"].(string)

	if deg, ok := qs["deg"].(string); ok {
		degree, err = strconv.Atoi(deg)
		if err != nil {
			return nil, err
		}
	}

	if up, ok := qs["upscale"].(string); ok {
		upscale, err = strconv.ParseBool(up)
		if err != nil {
			return nil, err
		}
	}

	if w, ok := qs["w"].(string); ok {
		width, err = strconv.Atoi(w)
		if err != nil {
			return nil, err
		}
	}

	if h, ok := qs["h"].(string); ok {
		height, err = strconv.Atoi(h)
		if err != nil {
			return nil, err
		}
	}

	filter, ok := qs["filter"].(string)
	if ok && !slices.Contains(constants.Filters, filter) {
		return nil, fmt.Errorf("parameter \"filter\" has wrong value. Available values are: %v", constants.Filters)
	}

	gravity, ok := qs["gravity"].(string)
	if ok && !slices.Contains(constants.Gravities, gravity) {
		return nil, invalidParameter("gravity", fmt.Sprintf("available values are: %v", constants.Gravities))
	}

	var focus *backend.Focus
	if fp, ok := qs["fp"].(string); ok {
		focus, err = parseFocus(fp)
		if err != nil {
			return nil, err
		}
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

	return &backend.Options{
		Background: background,
		Color:      color,
		Degree:     degree,
		Extend:     extend,
		Filter:     filter,
		Focus:      focus,
		Gravity:    gravity,
		Height:     height,
		Position:   position,
		Quality:    quality,
		Stick:      stick,
		Upscale:    upscale,
		Width:      width,
	}, nil
}

// parseFocus parses a "x,y" focus point, both fractions between 0 and 1.
func parseFocus(value string) (*backend.Focus, error) {
	parts := strings.Split(value, ",")
	if len(parts) != 2 {
		return nil, invalidParameter("fp", "should be x,y with values between 0 and 1")
	}
	var coords [2]float64
	for i := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(parts[i]), 64)
		if err != nil || math.IsNaN(v) || v < 0 || v > 1 {
			return nil, invalidParameter("fp", "should be x,y with values between 0 and 1")
		}
		coords[i] = v
	}
	return &backend.Focus{X: coords[0], Y: coords[1]}, nil
}

// parseDPR parses the device pixel ratio which multiplies the requested dimensions.
func parseDPR(value string) (float64, error) {
	dpr, err := strconv.ParseFloat(value, 64)
	if err != nil || math.IsNaN(dpr) || dpr <= 0 || dpr > maxDPR {
		return 0, invalidParameter("dpr", fmt.Sprintf("should be a number greater than 0 and lower or equal to %d", maxDPR))
	}
	return dpr, nil
}

// invalidParameter is answered with a 400 Bad Request.
func invalidParameter(name, message string) error {
	return binding.Errors{binding.NewError([]string{name}, "invalid parameter", message)}
}
