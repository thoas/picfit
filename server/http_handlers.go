package server

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/mholt/binding"
	"github.com/pkg/errors"

	api "gopkg.in/fukata/golang-stats-api-handler.v1"

	"github.com/thoas/picfit"
	"github.com/thoas/picfit/constants"
	"github.com/thoas/picfit/failure"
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
	if err != nil {
		return err
	}

	for k, v := range file.Headers {
		c.Header(k, v)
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

// upload uploads an image to the destination storage
func (h handlers) upload(c *gin.Context) error {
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
