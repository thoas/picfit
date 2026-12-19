package picfit

import (
	"bytes"
	"context"
	imagepkg "image"
	"image/png"
	"io"
	"log/slog"
	"testing"

	"github.com/thoas/picfit/config"
	"github.com/thoas/picfit/engine"
	"github.com/thoas/picfit/engine/backend"
	"github.com/thoas/picfit/image"
)

func TestCheckImageMaxDimension(t *testing.T) {
	tests := []struct {
		name          string
		max           config.AllowedSize
		width, height int
		wantErr       bool
	}{
		{"within limits", config.AllowedSize{Width: 10, Height: 10}, 10, 10, false},
		{"width exceeded", config.AllowedSize{Width: 10, Height: 10}, 20, 5, true},
		{"height exceeded", config.AllowedSize{Width: 10, Height: 10}, 5, 20, true},
		{"both exceeded", config.AllowedSize{Width: 10, Height: 10}, 20, 20, true},
		{"no height limit", config.AllowedSize{Width: 10}, 5, 20, false},
		{"no width limit", config.AllowedSize{Height: 10}, 20, 5, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &Processor{maxImageDimensions: &tt.max}
			err := p.checkImageMaxDimension(imagepkg.Config{Width: tt.width, Height: tt.height})
			if (err != nil) != tt.wantErr {
				t.Fatalf("checkImageMaxDimension(%dx%d) error = %v, wantErr %v", tt.width, tt.height, err, tt.wantErr)
			}
		})
	}
}

func TestCheckImageMaxPixels(t *testing.T) {
	tests := []struct {
		name          string
		maxPixels     int64
		maxDimensions *config.AllowedSize
		width, height int
		wantErr       bool
	}{
		{"portrait photo under the limit", 50_000_000, nil, 3746, 5630, false},
		{"exactly at the limit", 50_000_000, nil, 10_000, 5_000, false},
		{"over the limit", 50_000_000, nil, 10_000, 10_000, true},
		{"product larger than int32", 50_000_000, nil, 100_000, 100_000, true},
		{"limit disabled", 0, nil, 100_000, 100_000, false},
		{"pixels under the limit but side too long", 50_000_000, &config.AllowedSize{Width: 20_000, Height: 20_000}, 60_000, 800, true},
		{"both limits respected", 50_000_000, &config.AllowedSize{Width: 20_000, Height: 20_000}, 8064, 6048, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &Processor{maxImagePixels: tt.maxPixels, maxImageDimensions: tt.maxDimensions}
			err := p.checkImageMaxDimension(imagepkg.Config{Width: tt.width, Height: tt.height})
			if (err != nil) != tt.wantErr {
				t.Fatalf("checkImageMaxDimension(%dx%d) error = %v, wantErr %v", tt.width, tt.height, err, tt.wantErr)
			}
		})
	}
}

func TestHasImageLimits(t *testing.T) {
	tests := []struct {
		name string
		p    *Processor
		want bool
	}{
		{"no limit", &Processor{}, false},
		{"dimensions only", &Processor{maxImageDimensions: &config.AllowedSize{Width: 10}}, true},
		{"pixels only", &Processor{maxImagePixels: 10}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.p.hasImageLimits(); got != tt.want {
				t.Fatalf("hasImageLimits() = %t, want %t", got, tt.want)
			}
		})
	}
}

func TestDecodeConfigKeepsStream(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, imagepkg.NewRGBA(imagepkg.Rect(0, 0, 30, 20))); err != nil {
		t.Fatal(err)
	}
	original := buf.Bytes()
	file := &image.ImageFile{Stream: io.NopCloser(bytes.NewReader(original))}

	imageconfig, format, err := decodeConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	if imageconfig.Width != 30 || imageconfig.Height != 20 || format != "png" {
		t.Fatalf("got %dx%d %s, want 30x20 png", imageconfig.Width, imageconfig.Height, format)
	}

	data, err := io.ReadAll(file.Stream)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, original) {
		t.Fatalf("stream altered: got %d bytes, want %d", len(data), len(original))
	}
	if err := file.Stream.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestOperationsAttrs(t *testing.T) {
	attrs := operationsAttrs([]engine.EngineOperation{
		{Operation: engine.Thumbnail, Options: &backend.Options{Width: 40, Height: 40, Quality: 100, Upscale: true}},
		{Operation: engine.Flip},
	})
	got := map[string]string{}
	for _, a := range attrs {
		attr := a.(slog.Attr)
		got[attr.Key] = attr.Value.String()
	}
	if got["operations"] != "thumbnail,flip" {
		t.Fatalf("operations = %q", got["operations"])
	}
	if want := "thumbnail(width:40 height:40 quality:100 upscale:true) | flip"; got["options"] != want {
		t.Fatalf("options = %q, want %q", got["options"], want)
	}
}

func TestDefaultQualityPerFormat(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Engine.Quality = 80
	cfg.Engine.JpegQuality = 90
	cfg.Engine.WebpQuality = 70
	processor, err := NewProcessor(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		qs      map[string]any
		quality int
	}{
		{map[string]any{"op": "resize", "w": "10"}, 90},
		{map[string]any{"op": "resize", "w": "10", "fmt": "webp"}, 70},
		{map[string]any{"op": "resize", "w": "10", "fmt": "avif"}, 80},
		{map[string]any{"op": "resize", "w": "10", "q": "50"}, 50},
		{map[string]any{"op": []string{"op:resize w:10", "op:flip pos:h"}, "fmt": "webp"}, 70},
		{map[string]any{"op": []string{"op:resize w:10 q:40"}}, 40},
	} {
		input := &image.ImageFile{Filepath: "photo.jpg", Headers: map[string]string{}}
		parameters, err := processor.NewParameters(context.Background(), input, tc.qs)
		if err != nil {
			t.Fatal(err)
		}
		for _, operation := range parameters.operations {
			if operation.Options.Quality != tc.quality {
				t.Errorf("%v: quality = %d, want %d", tc.qs, operation.Options.Quality, tc.quality)
			}
		}
	}
}

func TestNewProcessorValidatesEngine(t *testing.T) {
	cfg := config.DefaultConfig()
	effort := 12
	cfg.Engine.AvifEffort = &effort
	if _, err := NewProcessor(context.Background(), cfg); err == nil {
		t.Fatal("an avif_effort of 12 is accepted")
	}
}
