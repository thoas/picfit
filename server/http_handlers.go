package server

import (
	"context"
	"fmt"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/gin-gonic/gin"
	"github.com/mholt/binding"
	"github.com/pkg/errors"

	api "gopkg.in/fukata/golang-stats-api-handler.v1"

	"github.com/thoas/picfit"
	"github.com/thoas/picfit/constants"
	"github.com/thoas/picfit/failure"
	"github.com/thoas/picfit/image"
	"github.com/thoas/picfit/payload"
)

// defaultCacheControl is the Cache-Control header of the images displayed when options.cache_control is empty.
const defaultCacheControl = "must-revalidate"

type handlers struct {
	processor    *picfit.Processor
	cacheControl string
}

func (h handlers) stats(c *gin.Context) {
	c.JSON(http.StatusOK, api.GetStats())
}

func (h handlers) panic(c *gin.Context) {
	panic(errors.WithStack(fmt.Errorf("KO")))
}

func (h handlers) error(c *gin.Context) {
	c.JSON(http.StatusInternalServerError, struct {
		Message string    `json:"message"`
		Time    time.Time `json:"time"`
	}{
		Message: "Internal server error",
		Time:    time.Now(),
	})
}

// healthcheck displays an ok response for healthcheck
func (h handlers) healthcheck(startedAt time.Time) func(c *gin.Context) {
	return func(c *gin.Context) {
		now := time.Now().UTC()

		uptime := now.Sub(startedAt)

		c.JSON(http.StatusOK, gin.H{
			"started_at":            startedAt.String(),
			"uptime":                uptime.String(),
			"status":                "Ok",
			"version":               constants.Version,
			"revision":              constants.Revision,
			"build_time":            constants.BuildTime,
			"compiler":              constants.Compiler,
			"latest_commit_message": constants.LatestCommitMessage,
			"ip_address":            c.ClientIP(),
		})
	}
}

// display displays and image using resizing parameters
func (h handlers) display(c *gin.Context) error {
	file, err := h.processor.ProcessContext(c,
		picfit.WithAsync(true),
		picfit.WithLoad(true),
		picfit.WithFallback(true))
	if errors.Is(err, failure.ErrFileNotModified) {
		// a 304 has the caching headers of the 200 it replaces
		c.Header("ETag", c.GetString("key"))
		c.Header("Cache-Control", h.cacheControl)
		return err
	}
	if err != nil {
		return err
	}

	for k, v := range file.Headers {
		c.Header(k, v)
	}

	disposition, err := contentDisposition(c.MustGet("parameters").(map[string]any), file.ContentType())
	if err != nil {
		return err
	}
	if disposition != "" {
		c.Header("Content-Disposition", disposition)
	}

	if _, ok := file.Headers["Cache-Control"]; !ok {
		c.Header("Cache-Control", h.cacheControl)
	}
	defer func() {
		file.Close()
	}()
	status := http.StatusOK
	if file.Status != 0 {
		status = file.Status
	}
	c.DataFromReader(status, -1, file.ContentType(), file.HTTPStream, nil)

	return nil
}

// info returns the dimensions, format and number of frames of a source
func (h handlers) info(c *gin.Context) error {
	info, err := h.processor.Info(c)
	if err != nil {
		return err
	}

	c.Header("Cache-Control", h.cacheControl)
	c.JSON(http.StatusOK, info)
	return nil
}

// multipartOverhead is the room left to the multipart encoding of an upload beyond its file.
const multipartOverhead = 1 << 20

// upload uploads an image to the destination storage
func (h handlers) upload(c *gin.Context) error {
	// the upload is a source: it is refused beyond the max source file size,
	// instead of being written to the disk whatever its size
	if max := h.processor.MaxSourceFileSize(); max > 0 {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, max+multipartOverhead)
	}
	multipartPayload := new(payload.Multipart)
	if err := binding.Bind(c.Request, multipartPayload); err != nil {
		return err
	}

	file, err := h.processor.Upload(context.Background(), multipartPayload)
	if err != nil {
		return err
	}

	c.JSON(http.StatusOK, gin.H{
		"filename": file.Filename(),
		"path":     file.Path(),
		"url":      file.URL(),
	})

	return nil
}

// delete deletes a file from storages
func (h handlers) delete(c *gin.Context) error {
	var (
		err         error
		path        = c.Param("parameters")
		key, exists = c.Get("key")
		ctx         = c.Request.Context()
	)

	if path == "" && !exists {
		return failure.ErrUnprocessable
	}

	if !exists {
		err = h.processor.Delete(ctx, path[1:])
	} else {
		err = h.processor.DeleteChild(ctx, key.(string))
	}

	if err != nil {
		return err
	}

	c.String(http.StatusOK, "Ok")

	return nil
}

// get generates an image synchronously and return its information from storages
func (h handlers) get(c *gin.Context) error {
	file, err := h.processor.ProcessContext(c,
		picfit.WithAsync(false),
		picfit.WithLoad(false))
	if err != nil {
		return err
	}
	defer func() {
		file.Close()
	}()
	c.JSON(http.StatusOK, gin.H{
		"filename": file.Filename(),
		"path":     file.Path(),
		"url":      file.URL(),
		"key":      file.Key,
	})

	return nil
}

// redirect redirects to the image using base url from storage
func (h handlers) redirect(c *gin.Context) error {
	file, err := h.processor.ProcessContext(c,
		picfit.WithAsync(false),
		picfit.WithLoad(false))
	if err != nil {
		return err
	}
	defer func() {
		file.Close()
	}()
	c.Redirect(http.StatusMovedPermanently, file.URL())

	return nil
}

func pprofHandler(h http.HandlerFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		h.ServeHTTP(c.Writer, c.Request)
	}
}

// contentDisposition returns the Content-Disposition header asked by the filename and attachment parameters.
// filename has no extension: the extension of the output format is appended.
func contentDisposition(params map[string]any, contentType string) (string, error) {
	name, _ := params[constants.FilenameParamName].(string)
	attachment := false
	if value, ok := params[constants.AttachmentParamName].(string); ok && value != "" {
		var err error
		if attachment, err = strconv.ParseBool(value); err != nil {
			return "", binding.Errors{binding.NewError([]string{constants.AttachmentParamName}, "invalid parameter",
				constants.AttachmentParamName+": should be a boolean")}
		}
	}
	if name == "" && !attachment {
		return "", nil
	}

	disposition := "inline"
	if attachment {
		disposition = "attachment"
	}

	name = sanitizeFilename(name)
	if name == "" {
		name = "image"
	}
	if extension, ok := image.Extensions[contentType]; ok {
		name += "." + extension
	}
	// non ASCII names are encoded as filename*=utf-8''...
	return mime.FormatMediaType(disposition, map[string]string{"filename": name}), nil
}

// sanitizeFilename keeps the base name, without control characters, quotes or path separators.
func sanitizeFilename(name string) string {
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`"\/:*?<>|`, r) {
			return -1
		}
		return r
	}, name)
	name = strings.Trim(strings.TrimSpace(name), ".")
	if len(name) > 200 {
		name = strings.ToValidUTF8(name[:200], "")
	}
	return name
}
