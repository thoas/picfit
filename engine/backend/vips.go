package backend

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"math"
	"os"
	"slices"
	"sync"

	vips "github.com/cshum/vipsgen/v2/vips816"
	"github.com/pkg/errors"

	"github.com/thoas/picfit/constants"
	imagefile "github.com/thoas/picfit/image"
)

var (
	vipsStartup sync.Once

	vipsFlipDirections = map[string]vips.Direction{
		"h": vips.DirectionHorizontal,
		"v": vips.DirectionVertical,
	}

	// imaging rotates counter-clockwise whereas libvips rotates clockwise.
	vipsRotateAngles = map[int]vips.Angle{
		90:  vips.AngleD270,
		180: vips.AngleD180,
		270: vips.AngleD90,
	}

	// vipsSourceTypes are the source formats handled by libvips,
	// the others are handed back to the next backend.
	vipsSourceTypes = []vips.ImageType{
		vips.ImageTypeJpeg,
		vips.ImageTypePng,
		vips.ImageTypeWebp,
		vips.ImageTypeGif,
		vips.ImageTypeTiff,
		// avif and heic sources are reported as heif, both use the heif loader
		vips.ImageTypeHeif,
		vips.ImageTypeAvif,
		vips.ImageTypeJxl,
		// rendered by librsvg, which does not load external resources
		vips.ImageTypeSvg,
	}
)

type scaleMode int

const (
	modeResize scaleMode = iota
	modeThumbnail
	modeFit
)

type sizeFunc func(srcWidth, srcHeight, width, height int) (int, int)

// Vips is the libvips backend.
type Vips struct {
	// Encoding are the encoder settings, nil: DefaultEncoding.
	Encoding *Encoding
	// FastJpegShrink decodes JPEG sources at the smallest scale above the output size,
	// 1/2, 1/4 or 1/8. libvips keeps at least a factor of 2 for the final resize, which
	// decodes up to 4 times more pixels for a slightly sharper result.
	FastJpegShrink bool
	logger         *slog.Logger
}

// NewVips starts libvips once for the process and returns the backend.
// concurrency is the number of libvips worker threads per image, 0 uses the libvips default.
func NewVips(concurrency int, logger *slog.Logger) *Vips {
	if logger == nil {
		logger = slog.Default()
	}

	startVips(concurrency, logger)

	return &Vips{logger: logger}
}

// startVips starts libvips once for the process, the first caller sets the concurrency.
func startVips(concurrency int, logger *slog.Logger) {
	if logger == nil {
		logger = slog.Default()
	}

	vipsStartup.Do(func() {
		// Read by vips_init: disables loaders not designed for untrusted input (magick, pdf...).
		if _, ok := os.LookupEnv("VIPS_BLOCK_UNTRUSTED"); !ok {
			os.Setenv("VIPS_BLOCK_UNTRUSTED", "1")
		}

		vips.SetLogging(func(domain string, level vips.LogLevel, message string) {
			logger.Warn(message, slog.String("domain", domain))
		}, vips.LogLevelWarning)

		vips.Startup(&vips.Config{
			ConcurrencyLevel: concurrency,
			VectorEnabled:    true,
		})

		blockVipsOperations(VipsUntrustedFormats(), true)
	})
}

func (b *Vips) String() string {
	return "vips"
}

// Resize implements Backend.
func (b *Vips) Resize(ctx context.Context, dst io.Writer, img *imagefile.ImageFile, options *Options) error {
	return b.scale(ctx, dst, img, options, modeResize)
}

// Thumbnail implements Backend.
func (b *Vips) Thumbnail(ctx context.Context, dst io.Writer, img *imagefile.ImageFile, options *Options) error {
	return b.scale(ctx, dst, img, options, modeThumbnail)
}

// Fit implements Backend.
func (b *Vips) Fit(ctx context.Context, dst io.Writer, img *imagefile.ImageFile, options *Options) error {
	return b.scale(ctx, dst, img, options, modeFit)
}

// Flip implements Backend.
func (b *Vips) Flip(ctx context.Context, dst io.Writer, img *imagefile.ImageFile, options *Options) error {
	direction, ok := vipsFlipDirections[options.Position]
	if !ok {
		return fmt.Errorf("%w: flip transformation %q is not supported", ErrInvalidOptions, options.Position)
	}

	return b.transform(ctx, dst, img, options, func(image *vips.Image) error {
		return image.Flip(direction)
	})
}

// Rotate implements Backend.
func (b *Vips) Rotate(ctx context.Context, dst io.Writer, img *imagefile.ImageFile, options *Options) error {
	angle, ok := vipsRotateAngles[options.Degree]
	if !ok {
		return fmt.Errorf("%w: rotate transformation degree=%d is not supported", ErrInvalidOptions, options.Degree)
	}

	return b.transform(ctx, dst, img, options, func(image *vips.Image) error {
		return image.Rot(angle)
	})
}

// Effect implements Backend.
func (b *Vips) Effect(ctx context.Context, dst io.Writer, img *imagefile.ImageFile, options *Options) error {
	if options.Filter != constants.FilterBlur {
		return MethodNotImplementedError
	}

	return b.transform(ctx, dst, img, options, func(image *vips.Image) error {
		const maxSigma = 50
		sigma := min(max(image.Width(), image.Height())/20, maxSigma)
		if sigma <= 0 {
			return nil
		}

		return image.Gaussblur(float64(sigma), nil)
	})
}

// scale follows the GoImage rules: no upscale unless requested, output dimensions computed like imaging.
func (b *Vips) scale(ctx context.Context, dst io.Writer, img *imagefile.ImageFile, options *Options, mode scaleMode) error {
	if !vipsCanSave(options.Format) {
		return MethodNotImplementedError
	}

	data, image, err := b.load(ctx, img)
	if err != nil {
		return err
	}
	defer image.Close()

	focus, manualCrop := options.focus()
	manualCrop = manualCrop && mode == modeThumbnail
	extend := options.Extend && mode == modeFit && options.Width > 0 && options.Height > 0
	// detections and extend work on the first frame only
	animated := vipsIsAnimated(image, options.Format) && !extend && !(mode == modeThumbnail && options.detected())
	// libvips thumbnail drops the frames when it crops, they are cropped one by one instead
	manualCrop = manualCrop || (animated && mode == modeThumbnail)

	// Truncated images must fail like GoImage instead of being rendered grey.
	// thumbnail_buffer forwards its fail_on to the loader since libvips 8.19 only,
	// where it overrides the option string: both are set.
	loaderOptions := "fail_on=error"
	if animated {
		loaderOptions += ",n=-1"
	}

	size := resizeSize
	if mode == modeFit {
		size = fitSize
	}

	srcWidth, srcHeight := image.Width(), image.Height()
	width, height := size(srcWidth, srcHeight, options.Width, options.Height)
	factor := scalingFactor(srcWidth, srcHeight, options.Width, options.Height)

	result := image
	switch {
	case options.Width == 0 && options.Height == 0,
		factor >= 1 && !options.Upscale,
		width == srcWidth && height == srcHeight:
		if animated {
			all, err := vips.NewImageFromBuffer(data, &vips.LoadOptions{N: -1, FailOn: vips.FailOnError})
			if err != nil {
				return errors.WithStack(err)
			}
			defer all.Close()
			if err := all.Autorot(nil); err != nil {
				return errors.WithStack(err)
			}
			result = all
		}
	case manualCrop:
		coverWidth, coverHeight := coverSize(srcWidth, srcHeight, width, height)
		thumbnail, err := b.thumbnail(data, image, coverWidth, &vips.ThumbnailBufferOptions{
			Height:       coverHeight,
			Size:         vips.SizeForce,
			FailOn:       vips.FailOnError,
			OptionString: loaderOptions,
		})
		if err != nil {
			return errors.WithStack(err)
		}
		defer thumbnail.Close()

		left := cropOffset(coverWidth, width, focus.X)
		top := cropOffset(coverHeight, height, focus.Y)
		cropped, err := vipsCropPages(thumbnail, left, top, width, height)
		if err != nil {
			return err
		}
		if cropped != thumbnail {
			defer cropped.Close()
		}
		result = cropped
	default:
		// SizeForce gives the exact computed dimensions but stretches instead of cropping.
		thumbnailSize := vips.SizeForce
		crop := vips.InterestingNone
		if mode == modeThumbnail {
			thumbnailSize = vips.SizeBoth
			crop = vipsInteresting(options.Gravity)
		}

		thumbnail, err := b.thumbnail(data, image, width, &vips.ThumbnailBufferOptions{
			Height:       height,
			Size:         thumbnailSize,
			Crop:         crop,
			FailOn:       vips.FailOnError,
			OptionString: loaderOptions,
		})
		if err != nil {
			return errors.WithStack(err)
		}
		defer thumbnail.Close()
		result = thumbnail
	}

	if extend {
		if err := vipsExtend(result, options); err != nil {
			return err
		}
	}

	return b.save(dst, result, options)
}

// thumbnail is vips.NewThumbnailBuffer, with a stronger shrink-on-load for JPEG sources when FastJpegShrink is set.
// header is the source opened by load, data its content.
func (b *Vips) thumbnail(data []byte, header *vips.Image, width int, options *vips.ThumbnailBufferOptions) (*vips.Image, error) {
	shrink := jpegShrink(header.Width(), header.Height(), width, options.Height)
	if !b.FastJpegShrink || header.Format() != vips.ImageTypeJpeg || shrink < 2 {
		return vips.NewThumbnailBuffer(data, width, options)
	}

	image, err := vips.NewImageFromBuffer(data, &vips.LoadOptions{Shrink: shrink, FailOn: vips.FailOnError})
	if err != nil {
		return nil, err
	}
	// thumbnail_image rotates upright and resizes like thumbnail_buffer, without shrink-on-load
	if err := image.ThumbnailImage(width, &vips.ThumbnailImageOptions{
		Height: options.Height,
		Size:   options.Size,
		Crop:   options.Crop,
		FailOn: vips.FailOnError,
	}); err != nil {
		image.Close()
		return nil, err
	}
	return image, nil
}

// jpegShrink returns the largest JPEG shrink-on-load factor, 1, 2, 4 or 8, which keeps
// both dimensions of the upright source at least as large as width x height.
func jpegShrink(srcWidth, srcHeight, width, height int) int {
	if width <= 0 || height <= 0 {
		return 1
	}
	factor := min(float64(srcWidth)/float64(width), float64(srcHeight)/float64(height))
	for _, shrink := range []int{8, 4, 2} {
		if factor >= float64(shrink) {
			return shrink
		}
	}
	return 1
}

// vipsCropPages extracts the same area of every frame of an animated image.
func vipsCropPages(image *vips.Image, left, top, width, height int) (*vips.Image, error) {
	pageHeight := image.PageHeight()
	if pageHeight <= 0 || pageHeight >= image.Height() {
		return image, errors.WithStack(image.ExtractArea(left, top, width, height))
	}

	pages := image.Height() / pageHeight
	frames := make([]*vips.Image, 0, pages)
	defer func() {
		for _, frame := range frames {
			frame.Close()
		}
	}()
	for i := range pages {
		frame, err := image.Copy(nil)
		if err != nil {
			return nil, errors.WithStack(err)
		}
		frames = append(frames, frame)
		if err := frame.ExtractArea(left, i*pageHeight+top, width, height); err != nil {
			return nil, errors.WithStack(err)
		}
	}

	joined, err := vips.NewArrayjoin(frames, &vips.ArrayjoinOptions{Across: 1})
	if err != nil {
		return nil, errors.WithStack(err)
	}
	if err := joined.SetPageHeight(height); err != nil {
		joined.Close()
		return nil, errors.WithStack(err)
	}
	return joined, nil
}

func vipsInteresting(gravity string) vips.Interesting {
	switch gravity {
	case constants.GravitySmart:
		return vips.InterestingAttention
	case constants.GravityEntropy:
		return vips.InterestingEntropy
	default:
		return vips.InterestingCentre
	}
}

// vipsIsAnimated reports whether the image has several frames which the output format can keep.
func vipsIsAnimated(image *vips.Image, format imagefile.Format) bool {
	source := image.Format()
	return image.Pages() > 1 &&
		(source == vips.ImageTypeGif || source == vips.ImageTypeWebp) &&
		(format == imagefile.GIF || format == imagefile.WEBP)
}

// vipsExtend pads the image to options.Width x options.Height with the background color.
func vipsExtend(image *vips.Image, options *Options) error {
	if image.Width() == options.Width && image.Height() == options.Height {
		return nil
	}

	bg, err := options.background()
	if err != nil {
		return err
	}

	// the background is expressed in 8 bits sRGB, CMYK, grey or 16 bits images are converted first
	if image.Interpretation() != vips.InterpretationSrgb {
		if err := image.Colourspace(vips.InterpretationSrgb, nil); err != nil {
			return errors.WithStack(err)
		}
	}
	if bg.A < 255 && !image.HasAlpha() {
		if err := image.Addalpha(); err != nil {
			return errors.WithStack(err)
		}
	}

	background := []float64{float64(bg.R), float64(bg.G), float64(bg.B)}
	if image.HasAlpha() {
		background = append(background, float64(bg.A))
	}

	placement := options.placement()
	left := padOffset(image.Width(), options.Width, placement.X)
	top := padOffset(image.Height(), options.Height, placement.Y)

	return errors.WithStack(image.Embed(left, top, options.Width, options.Height, &vips.EmbedOptions{
		Extend:     vips.ExtendBackground,
		Background: background,
	}))
}

func (b *Vips) transform(ctx context.Context, dst io.Writer, img *imagefile.ImageFile, options *Options, trans func(*vips.Image) error) error {
	if !vipsCanSave(options.Format) {
		return MethodNotImplementedError
	}

	_, image, err := b.load(ctx, img)
	if err != nil {
		return err
	}
	defer image.Close()

	if err := trans(image); err != nil {
		return errors.WithStack(err)
	}

	return b.save(dst, image, options)
}

// load reads the source and opens it lazily, only the header is decoded here.
// Sources libvips cannot open are handed back to the next backend with a rewound stream.
func (b *Vips) load(ctx context.Context, img *imagefile.ImageFile) ([]byte, *vips.Image, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}

	data, err := imagefile.ReadAll(img.Stream)
	if err != nil {
		return nil, nil, errors.WithStack(err)
	}

	fallback := func(reason string) ([]byte, *vips.Image, error) {
		b.logger.WarnContext(ctx, "vips cannot handle image, falling back",
			slog.String("image", img.Filepath),
			slog.String("reason", reason),
		)
		rewind(img, data)
		return nil, nil, MethodNotImplementedError
	}

	// vipsgen panics on an empty buffer.
	if len(data) == 0 {
		return fallback("empty image")
	}

	image, err := vips.NewImageFromBuffer(data, &vips.LoadOptions{FailOn: vips.FailOnError})
	if err != nil {
		return fallback(err.Error())
	}

	if format := image.Format(); !slices.Contains(vipsSourceTypes, format) {
		image.Close()
		return fallback(fmt.Sprintf("unsupported source format %s", format))
	}

	if err := image.Autorot(nil); err != nil {
		image.Close()
		return nil, nil, errors.WithStack(err)
	}

	return data, image, nil
}

func (b *Vips) save(dst io.Writer, image *vips.Image, options *Options) error {
	if image.Interpretation() == vips.InterpretationCmyk {
		if err := image.Colourspace(vips.InterpretationSrgb, nil); err != nil {
			return errors.WithStack(err)
		}
	}

	var (
		buf      []byte
		err      error
		encoding = b.Encoding.orDefault()
	)
	switch options.Format {
	case imagefile.JPEG:
		buf, err = image.JpegsaveBuffer(&vips.JpegsaveBufferOptions{
			Q:              options.Quality,
			OptimizeCoding: true,
			Keep:           vips.Ptr(vips.KeepNone),
		})
	case imagefile.PNG:
		buf, err = image.PngsaveBuffer(&vips.PngsaveBufferOptions{
			// 0 is not passed to libvips, which uses its default
			Compression: optionalInt(encoding.PngCompression),
			// libvips does not filter rows by default, files are up to twice as big as Go's encoder
			Filter: vips.PngFilterAll,
			Keep:   vips.Ptr(vips.KeepNone),
		})
	case imagefile.WEBP:
		buf, err = image.WebpsaveBuffer(&vips.WebpsaveBufferOptions{
			Q: optionalInt(options.Quality),
			// 0 is a valid effort, the fastest
			Effort: vips.Ptr(encoding.WebpEffort),
			Keep:   vips.Ptr(vips.KeepNone),
		})
	case imagefile.GIF:
		buf, err = image.GifsaveBuffer(&vips.GifsaveBufferOptions{
			Keep: vips.Ptr(vips.KeepNone),
		})
	case imagefile.JXL:
		buf, err = image.JxlsaveBuffer(&vips.JxlsaveBufferOptions{
			Q:    optionalInt(options.Quality),
			Keep: vips.Ptr(vips.KeepNone),
		})
	case imagefile.AVIF:
		buf, err = image.HeifsaveBuffer(&vips.HeifsaveBufferOptions{
			Q:           options.Quality,
			Bitdepth:    8,
			Compression: vips.HeifCompressionAv1,
			// 0 is a valid effort, the fastest
			Effort: vips.Ptr(encoding.AvifEffort),
			Keep:   vips.Ptr(vips.KeepNone),
		})
	default:
		return MethodNotImplementedError
	}
	if err != nil {
		return errors.WithStack(err)
	}

	_, err = dst.Write(buf)
	return errors.WithStack(err)
}

// optionalInt returns nil for 0, which leaves the option to the default of libvips.
func optionalInt(value int) *int {
	if value == 0 {
		return nil
	}
	return &value
}

func vipsCanSave(format imagefile.Format) bool {
	switch format {
	case imagefile.JPEG, imagefile.PNG, imagefile.WEBP, imagefile.AVIF, imagefile.GIF:
		return true
	case imagefile.JXL:
		return vipsFormatAllowed("jxl")
	}
	return false
}

// ImageInfo describes a source image.
type ImageInfo struct {
	Format string
	Height int
	Pages  int
	Width  int
}

// Probe reads the header of an image with libvips,
// for the formats Go cannot decode and the number of frames of animations.
func Probe(data []byte) (ImageInfo, error) {
	startVips(0, nil)

	// vipsgen panics on an empty buffer.
	if len(data) == 0 {
		return ImageInfo{}, errors.New("empty image")
	}

	image, err := vips.NewImageFromBuffer(data, &vips.LoadOptions{FailOn: vips.FailOnError})
	if err != nil {
		return ImageInfo{}, errors.WithStack(err)
	}
	defer image.Close()

	return ImageInfo{
		Format: string(image.Format()),
		Height: image.Height(),
		Pages:  image.Pages(),
		Width:  image.Width(),
	}, nil
}

// resizeSize computes the dimensions like imaging.Resize: a zero dimension preserves the aspect ratio.
func resizeSize(srcWidth, srcHeight, width, height int) (int, int) {
	if width == 0 {
		width = int(max(1.0, math.Floor(float64(height)*float64(srcWidth)/float64(srcHeight)+0.5)))
	}
	if height == 0 {
		height = int(max(1.0, math.Floor(float64(width)*float64(srcHeight)/float64(srcWidth)+0.5)))
	}

	return width, height
}

// fitSize computes the dimensions like imaging.Fit: the image is bounded by width x height, never upscaled.
func fitSize(srcWidth, srcHeight, width, height int) (int, int) {
	if width == 0 || height == 0 {
		return resizeSize(srcWidth, srcHeight, width, height)
	}
	if srcWidth <= width && srcHeight <= height {
		return srcWidth, srcHeight
	}

	srcRatio := float64(srcWidth) / float64(srcHeight)
	if srcRatio > float64(width)/float64(height) {
		return resizeSize(srcWidth, srcHeight, width, int(float64(width)/srcRatio))
	}

	return resizeSize(srcWidth, srcHeight, int(float64(height)*srcRatio), height)
}

var _ Backend = (*Vips)(nil)
