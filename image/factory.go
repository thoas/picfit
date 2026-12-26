package image

import (
	"context"
	"net/url"
	"strings"

	"github.com/pkg/errors"
	"github.com/thoas/picfit/constants"
	"github.com/thoas/picfit/http"
	storagepkg "github.com/thoas/picfit/storage"
)

// FromURL retrieves an ImageFile from an url.
// client carries the user-agent and the optional fetch policy. A nil client
// uses an unrestricted client, which is the historical behavior.
func FromURL(ctx context.Context, u *url.URL, client *http.Client) (*ImageFile, error) {
	if client == nil {
		client = http.NewClient()
	}
	if err := client.ValidateURL(u); err != nil {
		return nil, err
	}
	storage := storagepkg.NewHTTPStorage(nil, client)

	// one request: the headers come with the content
	content, headers, err := storage.OpenWithHeadersFromURL(ctx, u)
	if err != nil {
		return nil, errors.WithStack(err)
	}

	return &ImageFile{
		Stream:   content,
		Headers:  headers,
		Filepath: strings.TrimPrefix(u.Path, "/"),
	}, nil
}

// FromStorage retrieves an ImageFile from storage
func FromStorage(ctx context.Context, storage *storagepkg.Storage, filepath string) (*ImageFile, error) {
	var file *ImageFile
	var err error

	f, stat, err := storage.OpenWithStat(ctx, filepath)
	if err != nil {
		return nil, errors.WithStack(err)
	}

	file = &ImageFile{
		Filepath: filepath,
		Storage:  storage,
	}

	contentType := file.ContentType()

	headers := map[string]string{
		"Content-Type": contentType,
	}
	// unknown when the HTTP server of an http+ storage does not send it
	if !stat.ModifiedTime.IsZero() {
		headers["Last-Modified"] = stat.ModifiedTime.Format(constants.ModifiedTimeFormat)
	}
	file.Stream = f
	file.Headers = headers
	return file, err
}
