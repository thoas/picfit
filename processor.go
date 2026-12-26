package picfit

import (
	"bytes"
	"context"
	stderrors "errors"
	"fmt"
	imagepkg "image"
	"io"
	"log/slog"
	"maps"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	filepathpkg "path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/cstockton/go-conv"
	"github.com/gin-gonic/gin"
	"github.com/mholt/binding"
	"github.com/pkg/errors"
	"github.com/thoas/picfit/storage"
	"github.com/ulule/gostorages"

	"github.com/thoas/picfit/config"
	"github.com/thoas/picfit/constants"
	"github.com/thoas/picfit/engine"
	"github.com/thoas/picfit/engine/backend"
	"github.com/thoas/picfit/failure"
	"github.com/thoas/picfit/hash"
	httppkg "github.com/thoas/picfit/http"
	"github.com/thoas/picfit/image"
	"github.com/thoas/picfit/payload"
	"github.com/thoas/picfit/store"
)

type Processor struct {
	Logger *slog.Logger

	config                     *config.Config
	destinationStorage         *storage.Storage
	destinationReadOnlyStorage *storage.Storage
	engine                     *engine.Engine
	sourceStorage              *storage.Storage
	store                      store.Store

	withSemaphore       bool
	semaphoreOperations []engine.Operation
	semaphore           chan struct{}
	maxImageDimensions  *config.AllowedSize
	maxImagePixels      int64

	maxSourceFileSize  int64
	maxAnimationFrames int

	fallbackImage  []byte
	fallbackName   string
	fallbackStatus int

	urlPolicy httppkg.FetchPolicy
	urlClient *httppkg.Client

	flights flightGroup

	// stores counts the images being stored after their response.
	stores sync.WaitGroup

	// faceMinScore is the confidence of a face for gravity=face, 0 when the detection is disabled.
	faceMinScore float64
}

// HasFallbackImage reports whether an image is displayed instead of a source that cannot be retrieved.
func (p *Processor) HasFallbackImage() bool {
	return p.fallbackImage != nil
}

// MaxSourceFileSize is the maximum size in bytes of a source, 0 for no limit.
func (p *Processor) MaxSourceFileSize() int64 {
	return p.maxSourceFileSize
}

// URLFetchPolicy is the policy applied to user-supplied url fetches.
func (p *Processor) URLFetchPolicy() httppkg.FetchPolicy {
	return p.urlPolicy
}

// URLClient is the HTTP client used to fetch a user-supplied url.
func (p *Processor) URLClient() *httppkg.Client {
	return p.urlClient
}

// Upload uploads a file to its storage
func (p *Processor) Upload(ctx context.Context, payload *payload.Multipart) (*image.ImageFile, error) {
	var fh io.ReadCloser

	if payload.Data == nil {
		return nil, binding.Errors{binding.NewError([]string{"data"}, binding.RequiredError, "the file field must be named data")}
	}
	fh, err := payload.Data.Open()
	if err != nil {
		return nil, err
	}

	filepath := payload.Data.Filename
	if err := p.sourceStorage.Save(ctx, fh, filepath); err != nil {
		return nil, errors.Wrapf(err, "unable to save data on storage as: %s", filepath)
	}
	if err := fh.Close(); err != nil {
		return nil, errors.WithStack(err)
	}
	return &image.ImageFile{
		Filepath: payload.Data.Filename,
		Storage:  p.sourceStorage,
	}, nil
}

// Store stores an image file with the defined filepath
func (p *Processor) Store(ctx context.Context, log *slog.Logger, filepath string, i *image.ImageFile) error {
	log.InfoContext(ctx, "Saving file on storage...")
	starttime := time.Now()
	if err := i.Save(ctx); err != nil {
		return err
	}

	endtime := time.Now()
	observeStage(stageStore, starttime)
	log.InfoContext(ctx, "File saved on storage",
		slog.Duration("duration", endtime.Sub(starttime)),
	)

	starttime = time.Now()
	if err := p.store.Set(ctx, i.Key, i.Filepath); err != nil {
		return errors.WithStack(err)
	}
	endtime = time.Now()
	defaultMetrics.histogram.WithLabelValues(
		"store",
		strings.ToLower(filepathpkg.Ext(filepath)),
	).Observe(endtime.Sub(starttime).Seconds())

	log.InfoContext(ctx, "Cache key saved on store",
		slog.Duration("duration", endtime.Sub(starttime)),
	)

	// Write children info only when we actually want to be able to delete things.
	if p.config.Options.EnableCascadeDelete {
		parentKey := hash.Tokey(filepath)

		parentKey = fmt.Sprintf("%s:children", parentKey)

		if err := p.store.AppendSlice(ctx, parentKey, i.Key); err != nil {
			return errors.WithStack(err)
		}

		log.InfoContext(ctx, "Put key into set in store",
			slog.String("set", parentKey),
			slog.String("value", filepath),
		)
	}

	return nil
}

// Wait waits for the images being stored after their response, until ctx is done.
// It is called at shutdown, once no request is processed anymore.
func (p *Processor) Wait(ctx context.Context) error {
	done := make(chan struct{})
	go func() {
		p.stores.Wait()
		close(done)
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("images are still being stored: %w", ctx.Err())
	}
}

// DeleteChild remove a child from store and storage
func (p *Processor) DeleteChild(ctx context.Context, key string) error {
	// Now, every child is a hash which points to a key/value pair in
	// Store which in turn points to a file in dst storage.
	dstfileRaw, err := p.store.Get(ctx, key)
	if err != nil {
		return errors.Wrapf(err, "unable to retrieve key %s", key)
	}

	if dstfileRaw != nil {
		dstfile, err := conv.String(dstfileRaw)
		if err != nil {
			return errors.Wrapf(err, "unable to cast %v to string", dstfileRaw)
		}

		// And try to delete it all.
		err = p.destinationStorage.Delete(ctx, dstfile)
		if err != nil {
			return errors.Wrapf(err, "unable to delete %s on storage", dstfile)
		}
	}

	if err := p.store.Delete(ctx, key); err != nil {
		return errors.Wrapf(err, "unable to delete key %s", key)
	}

	p.Logger.InfoContext(ctx, "Deleting child",
		slog.String("key", key))

	return nil
}

// Delete removes a file from store and storage
func (p *Processor) Delete(ctx context.Context, filepath string) error {
	p.Logger.InfoContext(ctx, "Deleting file on source storage",
		slog.String("file", filepath))

	if !p.FileExists(ctx, filepath) {
		p.Logger.InfoContext(ctx, "File does not exist anymore on source storage",
			slog.String("file", filepath))

		return errors.Wrapf(failure.ErrFileNotExists, "unable to delete, file does not exist: %s", filepath)
	}

	err := p.sourceStorage.Delete(ctx, filepath)
	if stderrors.Is(err, os.ErrNotExist) {
		// served by the base_url of an http+fs storage, but not from its location
		return errors.Wrapf(failure.ErrFileNotExists, "unable to delete, file does not exist: %s", filepath)
	}
	if err != nil {
		return errors.Wrapf(err, "unable to delete %s on source storage", filepath)
	}

	parentKey := hash.Tokey(filepath)

	childrenKey := fmt.Sprintf("%s:children", parentKey)

	exists, err := p.store.Exists(ctx, childrenKey)
	if err != nil {
		return errors.Wrapf(err, "unable to verify if %s exists", childrenKey)
	}

	if !exists {
		p.Logger.InfoContext(ctx, "Children key does not exist in set",
			slog.String("key", childrenKey),
			slog.String("set", parentKey))

		return nil
	}

	// Get the list of items to cleanup.
	children, err := p.store.GetSlice(ctx, childrenKey)
	if err != nil {
		return errors.Wrapf(err, "unable to retrieve children set %s", childrenKey)
	}

	if children == nil {
		p.Logger.InfoContext(ctx, "No children to delete in set",
			slog.String("set", parentKey))

		return nil
	}

	for _, s := range children {
		key, err := conv.String(s)
		if err != nil {
			return err
		}

		err = p.DeleteChild(ctx, key)
		if err != nil {
			return errors.Wrapf(err, "unable to delete child %s", key)
		}
	}

	// Delete them right away, we don't care about them anymore.
	p.Logger.InfoContext(ctx, "Delete set %s",
		slog.String("set", childrenKey))

	if err := p.store.Delete(ctx, childrenKey); err != nil {
		return errors.Wrapf(err, "unable to delete key %s", childrenKey)
	}

	return nil
}

// ProcessContext processes a gin.Context generates and retrieves an ImageFile
func (p *Processor) ProcessContext(c *gin.Context, opts ...Option) (*image.ImageFile, error) {
	var (
		storeKey = c.MustGet("key").(string)
		force    = c.Query("force")
		options  = newOptions(opts...)
		ctx      = c.Request.Context()
		log      = p.Logger.With(slog.String("key", storeKey))

		modifiedSince = c.Request.Header.Get("If-Modified-Since")
		conditional   = modifiedSince != ""
	)

	if options.Load {
		// display is the only response with an ETag
		conditional = isConditional(c.Request, storeKey)
	}
	if conditional && force == "" {
		exists, err := p.store.Exists(ctx, storeKey)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", failure.ErrStoreUnavailable, err)
		}

		if exists {
			log.InfoContext(ctx, "Cache key already exists on store, file not modified",
				slog.String("modified-since", modifiedSince),
				slog.String("none-match", c.Request.Header.Get("If-None-Match")))

			return nil, failure.ErrFileNotModified
		}
	}

	if force == "" {
		// try to retrieve image from the k/v rtore
		filepathRaw, err := p.store.Get(ctx, storeKey)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", failure.ErrStoreUnavailable, err)
		}

		if filepathRaw != nil {
			filepath, err := conv.String(filepathRaw)
			if err != nil {
				return nil, errors.WithStack(err)
			}

			log.InfoContext(ctx, "Cache key already found in store, retrieve image from destination storage...",
				slog.String("filepath", filepath))

			starttime := time.Now()
			img, err := p.fileFromStorage(ctx, storeKey, filepath, options.Load)
			// no such file, just reprocess (maybe file cache was purged)
			if err != nil {
				if stderrors.Is(err, gostorages.ErrNotExist) || stderrors.Is(err, os.ErrNotExist) {
					return p.processImage(c, storeKey, options)
				}

				return nil, errors.WithStack(err)
			}

			endtime := time.Now()
			log.InfoContext(ctx, "Image successfully retrieved from destination storage",
				slog.Duration("duration", endtime.Sub(starttime)),
				slog.String("image", img.Filepath))

			defaultMetrics.histogram.WithLabelValues(
				"load",
				strings.ToLower(filepathpkg.Ext(filepath)),
			).Observe(endtime.Sub(starttime).Seconds())
			img.HTTPStream = img.Stream
			return img, nil
		}

		// Image not found from the Store, we need to process it
		// URL available in Query String
		log.InfoContext(ctx, "Cache key not found in store, image will be retrieved from source storage...")
	} else {
		log.InfoContext(ctx, "Force activated, key will be re-processed")
	}

	return p.processImage(c, storeKey, options)
}

func (p *Processor) fileFromStorage(ctx context.Context, key string, filepath string, load bool) (*image.ImageFile, error) {
	var (
		file = &image.ImageFile{
			Key:      key,
			Storage:  p.destinationReadOnlyStorage,
			Filepath: filepath,
			Headers:  map[string]string{},
		}
		err error
	)

	if load {
		file, err = image.FromStorage(ctx, p.destinationReadOnlyStorage, filepath)
		if err != nil {
			return nil, err
		}
	}

	file.Headers["ETag"] = key
	return file, nil
}

// sourceRequest is what a processing needs from its request. It is read before the processing
// is shared: the gin.Context must not be used once its handler returned.
type sourceRequest struct {
	key string
	url *url.URL
	// body is the source sent in the request's body (POST /display), nil otherwise.
	body       []byte
	bodyType   string
	qs         map[string]any
	autoFormat any
	options    Options
}

// processImage processes the image of the request, once for the identical requests received at the same time.
func (p *Processor) processImage(c *gin.Context, storeKey string, options Options) (*image.ImageFile, error) {
	req := sourceRequest{
		key:     storeKey,
		qs:      c.MustGet("parameters").(map[string]any),
		options: options,
	}
	if u, ok := c.Get("url"); ok {
		req.url = u.(*url.URL)
	}
	if format, ok := c.Get(constants.AutoFormatCtx); ok {
		req.autoFormat = format
	}
	if c.Request.Method == http.MethodPost {
		body, err := p.readBody(c.Request)
		if err != nil {
			return nil, err
		}
		req.body = body
		req.bodyType = c.ContentType()
	}

	// get, redirect and display store and answer differently, a source sent is not shared
	// with requests reading it from the storage
	flightKey := fmt.Sprintf("%s:%t:%t:%t", storeKey, options.Async, options.Fallback, req.body != nil)
	result, shared, err := p.flights.do(c.Request.Context(), flightKey, func(ctx context.Context) (*processed, error) {
		return p.process(ctx, req)
	})
	if shared {
		defaultMetrics.coalesced.Inc()
	}
	if err != nil {
		return nil, err
	}
	return result.imageFile(), nil
}

// process retrieves, checks, transforms and stores the image of req.
func (p *Processor) process(ctx context.Context, req sourceRequest) (*processed, error) {
	var (
		storeKey = req.key
		qs       = req.qs
		options  = req.options
		log      = p.Logger.With(slog.String("key", storeKey))
	)

	maxBytes, err := parseMaxBytes(qs)
	if err != nil {
		return nil, err
	}

	starttime := time.Now()
	file, filepath, err := p.source(ctx, req)
	fallback := false
	if err != nil {
		if !options.Fallback || !p.canFallback(ctx, err) {
			return nil, errors.Wrap(sourceError(ctx, err), "unable to process image")
		}
		log.WarnContext(ctx, "Source cannot be retrieved, fallback image displayed", slog.Any("error", err))
		file = p.fallbackFile()
		fallback = true
	}
	defer func() {
		if file.Stream != nil {
			file.Stream.Close()
		}
	}()

	if err := p.checkSourceFileSize(file); err != nil {
		var bindingErrors binding.Errors
		if stderrors.As(err, &bindingErrors) {
			return nil, err
		}
		return nil, sourceError(ctx, err)
	}
	endtime := time.Now()
	observeStage(stageFetch, starttime)

	if err := convertICO(file); err != nil {
		return nil, err
	}

	checkstart := time.Now()
	sourceconfig, sourceformat, err := decodeConfig(file)
	if err != nil && p.hasImageLimits() {
		// Go cannot read the header of heic, jxl or svg sources, libvips can
		var info backend.ImageInfo
		if info, err = probe(file); err == nil {
			sourceconfig = imagepkg.Config{Width: info.Width, Height: info.Height}
			sourceformat = info.Format
		}
	}
	if err != nil {
		// the dimensions of an unreadable header cannot be checked
		if p.hasImageLimits() {
			return nil, fmt.Errorf("%w: %w", failure.ErrUnprocessableImage, err)
		}
		sourceformat = "unknown"
	}
	if err := p.checkImageMaxDimension(sourceconfig); err != nil {
		return nil, err
	}
	if err := p.checkAnimationFrames(file, sourceformat); err != nil {
		return nil, err
	}
	observeStage(stageCheck, checkstart)

	defaultMetrics.histogram.WithLabelValues(
		"load",
		strings.ToLower(filepathpkg.Ext(filepath)),
	).Observe(endtime.Sub(starttime).Seconds())
	defaultMetrics.sourcePixels.WithLabelValues(sourceformat).
		Observe(float64(sourceconfig.Width) * float64(sourceconfig.Height))

	log = log.With(
		slog.String("image", file.Filepath),
		slog.String("source-format", sourceformat),
		slog.Int("source-width", sourceconfig.Width),
		slog.Int("source-height", sourceconfig.Height),
		slog.Int("source-pixels", sourceconfig.Width*sourceconfig.Height),
	)

	log.InfoContext(ctx, "Stream image retrieved from storage to process",
		slog.Duration("duration", endtime.Sub(starttime)))

	// the format negotiated from the Accept header, animated gif keep their format
	if req.autoFormat != nil && qs[constants.FormatParamName] == nil && file.Format() != "gif" {
		withFormat := make(map[string]any, len(qs)+1)
		maps.Copy(withFormat, qs)
		withFormat[constants.FormatParamName] = req.autoFormat
		qs = withFormat
	}

	parameters, err := p.NewParameters(ctx, file, qs)
	if err != nil {
		return nil, errors.Wrap(err, "unable to process image")
	}
	log = log.With(operationsAttrs(parameters.operations)...)

	var containsSemaphoreOps bool
	for i := range parameters.operations {
		if slices.Contains(p.semaphoreOperations, parameters.operations[i].Operation) {
			containsSemaphoreOps = true
			break
		}
	}
	if p.withSemaphore && containsSemaphoreOps {
		// Wait for a slot in the semaphore
		semaphorewait := time.Now()
		defaultMetrics.waiting.Inc()
		select {
		case <-ctx.Done():
			defaultMetrics.waiting.Dec()
			return nil, ctx.Err()
		case p.semaphore <- struct{}{}:
		}
		defaultMetrics.waiting.Dec()
		defaultMetrics.running.Inc()
		observeStage(stageWait, semaphorewait)
		log.InfoContext(ctx, "semaphore acquired", slog.Float64("semaphone-wait-duration-sec", time.Since(semaphorewait).Seconds()))

		defer func() {
			<-p.semaphore
			defaultMetrics.running.Dec()
			log.InfoContext(ctx, "semaphore released")
		}()
	}

	starttime = time.Now()
	ctxtimeout, cancel := context.WithTimeout(ctx, time.Second*time.Duration(p.config.Options.TransformTimeout))
	defer cancel()

	p.focusOnFaces(ctx, log, file, parameters)

	var data []byte
	if maxBytes > 0 && lossy(parameters.operations) {
		data, err = p.transformUnder(ctxtimeout, parameters, maxBytes)
	} else {
		buf := bytes.Buffer{}
		_, err = p.engine.Transform(ctxtimeout, &buf, parameters.output, parameters.operations)
		data = buf.Bytes()
	}
	if err != nil {
		return nil, transformError(ctx, ctxtimeout, err)
	}
	observeStage(stageTransform, starttime)
	defaultMetrics.outputBytes.WithLabelValues(parameters.output.Format()).Observe(float64(len(data)))

	filename := p.ShardFilename(storeKey)
	file.Filepath = fmt.Sprintf("%s.%s", filename, file.Format())
	file.Storage = p.destinationStorage
	file.Key = storeKey
	// the source's own ETag, received with a url, is not the one of the generated image
	delete(file.Headers, "Etag")
	file.Headers["ETag"] = storeKey

	file.StorageStream = bytes.NewReader(data)
	switch {
	case fallback:
		// the fallback image is not stored: the source may come back
		delete(file.Headers, "ETag")
		file.Headers["Cache-Control"] = "no-cache"
		file.Status = p.fallbackStatus
	case options.Async:
		p.stores.Go(func() {
			storectx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second*60)
			defer cancel()

			if err := p.Store(storectx, log, filepath, file); err != nil {
				log.ErrorContext(storectx, "storage failed", slog.Any("error", err))
			}
		})
	default:
		if err := p.Store(ctx, log, filepath, file); err != nil {
			log.ErrorContext(ctx, "storage failed", slog.Any("error", err))
		}
	}

	endtime = time.Now()
	defaultMetrics.histogram.WithLabelValues(
		"transform",
		strings.ToLower(filepathpkg.Ext(filepath)),
	).Observe(endtime.Sub(starttime).Seconds())

	log.InfoContext(ctx, "Image successfully processed",
		slog.String("destination", file.Filepath),
		slog.Duration("duration", endtime.Sub(starttime)))

	return &processed{file: file, data: data}, nil
}

// convertICO converts an icon source to png, which the backends read.
func convertICO(file *image.ImageFile) error {
	if file.Format() != "ico" || file.Stream == nil {
		return nil
	}
	data, err := image.ReadAll(file.Stream)
	file.Stream.Close()
	if err != nil {
		return errors.WithStack(err)
	}
	converted, err := image.ICOToPNG(data)
	if err != nil {
		return fmt.Errorf("%w: %w", failure.ErrUnprocessableImage, err)
	}
	file.Stream = image.NewBuffered(converted)
	if file.Headers == nil {
		file.Headers = map[string]string{}
	}
	file.Headers["Content-Type"] = "image/png"
	file.Filepath = strings.TrimSuffix(file.Filepath, filepathpkg.Ext(file.Filepath)) + ".png"
	return nil
}

// minMaxBytesQuality is the lowest quality max_bytes goes down to.
const minMaxBytesQuality = 10

// parseMaxBytes parses the max_bytes parameter, 0 when absent.
func parseMaxBytes(qs map[string]any) (int, error) {
	value, ok := qs[constants.MaxBytesParamName].(string)
	if !ok || value == "" {
		return 0, nil
	}
	maxBytes, err := strconv.Atoi(value)
	if err != nil || maxBytes <= 0 {
		return 0, invalidParameter(constants.MaxBytesParamName, "should be a positive integer")
	}
	return maxBytes, nil
}

// lossy reports whether the output format has a quality which lowers its size.
func lossy(operations []engine.EngineOperation) bool {
	if len(operations) == 0 || operations[len(operations)-1].Options == nil {
		return false
	}
	switch operations[len(operations)-1].Options.Format {
	case image.JPEG, image.WEBP, image.AVIF, image.JXL:
		return true
	}
	return false
}

// transformUnder transforms the image with the highest quality whose result is at most maxBytes,
// found by a binary search between the requested quality and minMaxBytesQuality.
// When no quality is low enough, the result of the lowest quality is returned.
func (p *Processor) transformUnder(ctx context.Context, parameters *Parameters, maxBytes int) ([]byte, error) {
	source, err := image.ReadAll(parameters.output.Stream)
	if err != nil {
		return nil, err
	}
	transform := func(quality int) ([]byte, error) {
		for i := range parameters.operations {
			if parameters.operations[i].Options != nil {
				parameters.operations[i].Options.Quality = quality
			}
		}
		parameters.output.Stream = image.NewBuffered(source)
		buf := bytes.Buffer{}
		_, err := p.engine.Transform(ctx, &buf, parameters.output, parameters.operations)
		return buf.Bytes(), err
	}

	quality := parameters.operations[len(parameters.operations)-1].Options.Quality
	data, err := transform(quality)
	if err != nil || len(data) <= maxBytes || quality <= minMaxBytesQuality {
		return data, err
	}

	var best []byte
	low, high := minMaxBytesQuality, quality-1
	for low <= high {
		mid := (low + high) / 2
		attempt, err := transform(mid)
		if err != nil {
			return nil, err
		}
		if len(attempt) <= maxBytes {
			best, low = attempt, mid+1
		} else {
			high = mid - 1
			if mid == minMaxBytesQuality {
				// the smallest result possible
				data = attempt
			}
		}
	}
	if best != nil {
		return best, nil
	}
	return data, nil
}

// sourceError classifies an error retrieving the source.
func sourceError(ctx context.Context, err error) error {
	var netErr net.Error
	switch {
	case ctx.Err() != nil,
		stderrors.Is(err, failure.ErrFileNotExists),
		stderrors.Is(err, httppkg.ErrURLNotAllowed):
		return err
	case stderrors.Is(err, context.DeadlineExceeded),
		stderrors.As(err, &netErr) && netErr.Timeout():
		return fmt.Errorf("%w: %w", failure.ErrSourceTimeout, err)
	}
	return fmt.Errorf("%w: %w", failure.ErrSourceUnavailable, err)
}

// transformError classifies an error of the engine.
func transformError(ctx, ctxtimeout context.Context, err error) error {
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case stderrors.Is(ctxtimeout.Err(), context.DeadlineExceeded):
		return fmt.Errorf("%w: %w", failure.ErrTransformTimeout, err)
	case stderrors.Is(err, backend.ErrInvalidOptions):
		return invalidParameter("op", err.Error())
	}
	return fmt.Errorf("%w: %w", failure.ErrUnprocessableImage, err)
}

// source retrieves the source image from its url or from the source storage.
func (p *Processor) source(ctx context.Context, req sourceRequest) (*image.ImageFile, string, error) {
	if req.body != nil {
		filepath, _ := req.qs["path"].(string)
		contentType := req.bodyType
		if !strings.HasPrefix(contentType, "image/") {
			contentType = http.DetectContentType(req.body)
		}
		return &image.ImageFile{
			Filepath: filepath,
			Headers:  map[string]string{"Content-Type": contentType},
			Stream:   image.NewBuffered(req.body),
		}, filepath, nil
	}
	if req.url != nil {
		file, err := image.FromURL(ctx, req.url, p.urlClient)
		return file, "", err
	}

	filepath, _ := req.qs["path"].(string)
	// no Stat before: it would cost a second request to the remote storages
	file, err := image.FromStorage(ctx, p.sourceStorage, filepath)
	if stderrors.Is(err, gostorages.ErrNotExist) {
		return nil, filepath, errors.Wrapf(failure.ErrFileNotExists, "unable to process image, file does not exist: %s", filepath)
	}
	return file, filepath, err
}

// readBody reads the source sent in a request's body, within the max source file size.
func (p *Processor) readBody(r *http.Request) ([]byte, error) {
	var stream io.Reader = r.Body
	if p.maxSourceFileSize > 0 {
		if r.ContentLength > p.maxSourceFileSize {
			return nil, tooLarge(p.maxSourceFileSize)
		}
		stream = io.LimitReader(r.Body, p.maxSourceFileSize+1)
	}
	body, err := io.ReadAll(stream)
	if err != nil {
		return nil, errors.WithStack(err)
	}
	if p.maxSourceFileSize > 0 && int64(len(body)) > p.maxSourceFileSize {
		return nil, tooLarge(p.maxSourceFileSize)
	}
	if len(body) == 0 {
		return nil, binding.Errors{binding.NewError([]string{"body"}, failure.ErrFileNotExists.Error(), "the source is sent in the request's body")}
	}
	return body, nil
}

func tooLarge(max int64) error {
	return binding.Errors{binding.NewError([]string{"size"}, failure.ErrFileMaxSize.Error(), fmt.Sprintf("max source file size is %d bytes", max))}
}

// canFallback reports whether the fallback image replaces a source that cannot be retrieved:
// a url refused by the fetch policy or a cancelled request keep their error.
func (p *Processor) canFallback(ctx context.Context, err error) bool {
	return p.fallbackImage != nil && ctx.Err() == nil && !stderrors.Is(err, httppkg.ErrURLNotAllowed)
}

// fallbackFile returns the fallback image as a source.
func (p *Processor) fallbackFile() *image.ImageFile {
	file := &image.ImageFile{
		Filepath: p.fallbackName,
		Headers:  map[string]string{},
		Stream:   image.NewBuffered(p.fallbackImage),
	}
	if contentType := mime.TypeByExtension(filepathpkg.Ext(p.fallbackName)); contentType != "" {
		file.Headers["Content-Type"] = contentType
	}
	return file
}

// ShardFilename shards a filename based on config
func (p *Processor) ShardFilename(filename string) string {
	cfg := p.config

	results := hash.Shard(filename, cfg.Shard.Width, cfg.Shard.Depth, cfg.Shard.RestOnly)

	return strings.Join(results, "/")
}

func (p *Processor) GetKey(ctx context.Context, key string) (any, error) {
	return p.store.Get(ctx, key)
}

func (p *Processor) KeyExists(ctx context.Context, key string) (bool, error) {
	return p.store.Exists(ctx, key)
}

func (p *Processor) FileExists(ctx context.Context, name string) bool {
	_, err := p.sourceStorage.Stat(ctx, name)
	return !errors.Is(err, gostorages.ErrNotExist)
}

func (p *Processor) OpenFile(ctx context.Context, name string) (io.ReadCloser, error) {
	return p.sourceStorage.Open(ctx, name)
}

// operationsAttrs returns operation names and their options as log attributes,
// e.g. operations="thumbnail,flip" options="thumbnail(width:40 ...) | flip(...)"
func operationsAttrs(operations []engine.EngineOperation) []any {
	names := make([]string, 0, len(operations))
	options := make([]string, 0, len(operations))
	for _, op := range operations {
		names = append(names, op.Operation.String())
		if op.Options != nil {
			options = append(options, fmt.Sprintf("%s(%s)", op.Operation, op.Options))
		} else {
			options = append(options, op.Operation.String())
		}
	}
	return []any{
		slog.String("operations", strings.Join(names, ",")),
		slog.String("options", strings.Join(options, " | ")),
	}
}

type readCloser struct {
	io.Reader
	io.Closer
}

// decodeConfig reads the image header without consuming file.Stream:
// the bytes read by the decoder are replayed before the rest of the stream.
func decodeConfig(file *image.ImageFile) (imagepkg.Config, string, error) {
	if file.Stream == nil {
		return imagepkg.Config{}, "", errors.New("image has no stream")
	}
	if buffered, ok := file.Stream.(*image.Buffered); ok {
		if data, unread := buffered.Unread(); unread {
			return imagepkg.DecodeConfig(bytes.NewReader(data))
		}
	}
	var (
		stream = file.Stream
		header bytes.Buffer
	)
	imageconfig, format, err := imagepkg.DecodeConfig(io.TeeReader(stream, &header))
	file.Stream = readCloser{Reader: io.MultiReader(&header, stream), Closer: stream}
	return imageconfig, format, err
}

// checkSourceFileSize reads the source in memory once, up to the maximum size:
// the next steps read it from there without copying it.
func (p *Processor) checkSourceFileSize(file *image.ImageFile) error {
	if file.Stream == nil {
		return nil
	}
	if _, ok := file.Stream.(*image.Buffered); ok && p.maxSourceFileSize <= 0 {
		return nil
	}
	tooLarge := tooLarge(p.maxSourceFileSize)

	var stream io.Reader = file.Stream
	if p.maxSourceFileSize > 0 {
		size := int64(-1)
		if sized, ok := file.Stream.(image.Sized); ok {
			size = sized.Size()
		}
		// a source which announces its size is refused before being read
		if size > p.maxSourceFileSize {
			file.Stream.Close()
			return tooLarge
		}
		stream = sizedReader{Reader: io.LimitReader(file.Stream, p.maxSourceFileSize+1), size: size}
	}
	data, err := image.ReadAll(stream)
	file.Stream.Close()
	if err != nil {
		return errors.WithStack(err)
	}
	if p.maxSourceFileSize > 0 && int64(len(data)) > p.maxSourceFileSize {
		return tooLarge
	}
	file.Stream = image.NewBuffered(data)
	return nil
}

// sizedReader is a reader whose size is known, -1 when it is not.
type sizedReader struct {
	io.Reader
	size int64
}

// Size implements image.Sized.
func (r sizedReader) Size() int64 {
	return r.size
}

// checkAnimationFrames counts the frames of gif and webp sources with libvips.
func (p *Processor) checkAnimationFrames(file *image.ImageFile, format string) error {
	if p.maxAnimationFrames <= 0 || (format != "gif" && format != "webp") {
		return nil
	}
	info, err := probe(file)
	if err != nil {
		return errors.WithStack(err)
	}
	if info.Pages > p.maxAnimationFrames {
		return binding.Errors{binding.NewError([]string{"frames"}, failure.ErrFileMaxFrames.Error(), fmt.Sprintf("max animation frames is %d, image has %d", p.maxAnimationFrames, info.Pages))}
	}
	return nil
}

// probe reads the source in memory and its header with libvips.
func probe(file *image.ImageFile) (backend.ImageInfo, error) {
	if file.Stream == nil {
		return backend.ImageInfo{}, errors.New("image has no stream")
	}
	data, err := image.ReadAll(file.Stream)
	file.Stream.Close()
	file.Stream = image.NewBuffered(data)
	if err != nil {
		return backend.ImageInfo{}, errors.WithStack(err)
	}
	return backend.Probe(data)
}

func (p *Processor) hasImageLimits() bool {
	return p.maxImageDimensions != nil || p.maxImagePixels > 0
}

func (p *Processor) checkImageMaxDimension(imageconfig imagepkg.Config) error {
	if p.maxImageDimensions != nil {
		maxWidth, maxHeight := p.maxImageDimensions.Width, p.maxImageDimensions.Height
		if (maxWidth > 0 && imageconfig.Width > maxWidth) || (maxHeight > 0 && imageconfig.Height > maxHeight) {
			return binding.Errors{binding.NewError([]string{"dimensions"}, failure.ErrFileMaxDimensions.Error(), fmt.Sprintf("max dimensions is %d x %d", p.maxImageDimensions.Width, p.maxImageDimensions.Height))}
		}
	}
	// int64 so that huge dimensions cannot overflow the product
	if pixels := int64(imageconfig.Width) * int64(imageconfig.Height); p.maxImagePixels > 0 && pixels > p.maxImagePixels {
		return binding.Errors{binding.NewError([]string{"dimensions"}, failure.ErrFileMaxDimensions.Error(), fmt.Sprintf("max pixels is %d, image is %d x %d", p.maxImagePixels, imageconfig.Width, imageconfig.Height))}
	}
	return nil
}

// focusOnFaces sets the focal point of the thumbnails with gravity=face on the
// faces of the source, detected once. Without faces, they use the smart gravity
// when libvips handles the image, the center otherwise. The first operation only
// is applied to the source: the next ones do not look for faces.
// source is the source file, whose stream is read in memory to detect the faces.
func (p *Processor) focusOnFaces(ctx context.Context, log *slog.Logger, source *image.ImageFile, parameters *Parameters) {
	fallback := constants.GravityCenter
	if p.engine.Detects(parameters.output.ContentType()) {
		fallback = constants.GravitySmart
	}

	var faces *backend.Faces
	for i := range parameters.operations {
		options := parameters.operations[i].Options
		if options == nil || options.Gravity != constants.GravityFace {
			continue
		}
		options.Gravity = fallback
		// a thumbnail without both dimensions does not crop
		if i > 0 || options.Focal != nil || parameters.operations[i].Operation != engine.Thumbnail ||
			options.Width == 0 || options.Height == 0 {
			continue
		}

		if faces == nil {
			var err error
			faces, err = p.detectFaces(ctx, log, source)
			// the output is transformed from the source, read in memory
			parameters.output.Stream = source.Stream
			if err != nil {
				continue
			}
		}
		if focal, ok := faces.Focal(options.Width, options.Height); ok {
			options.Focal = &focal
		}
	}
}

// detectFaces returns the faces of the source; the transformation reports a source it cannot read.
func (p *Processor) detectFaces(ctx context.Context, log *slog.Logger, file *image.ImageFile) (*backend.Faces, error) {
	start := time.Now()
	if file.Stream == nil {
		return nil, errors.New("image has no stream")
	}
	data, err := image.ReadAll(file.Stream)
	file.Stream.Close()
	file.Stream = image.NewBuffered(data)
	if err != nil {
		return nil, err
	}

	faces, err := backend.DetectFaces(data, p.faceMinScore)
	observeStage(stageDetect, start)
	if err != nil {
		defaultMetrics.faceDetections.WithLabelValues("error").Inc()
		log.WarnContext(ctx, "Faces cannot be detected", slog.Any("error", err))
		return nil, err
	}

	result := "found"
	if len(faces.Faces) == 0 {
		result = "none"
	}
	defaultMetrics.faceDetections.WithLabelValues(result).Inc()
	log.InfoContext(ctx, "Faces detected", slog.Int("faces", len(faces.Faces)), slog.Duration("duration", time.Since(start)))
	return faces, nil
}
