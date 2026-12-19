package storage

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/thoas/picfit/constants"
	"github.com/ulule/gostorages"

	"github.com/thoas/picfit/failure"
	httppkg "github.com/thoas/picfit/http"
)

// HTTPStorage wraps a storage
type HTTPStorage struct {
	gostorages.Storage
	httpclient *httppkg.Client
}

// HeaderKeys represents the list of headers
var HeaderKeys = []string{
	"Age",
	"Content-Type",
	"Last-Modified",
	"Date",
	"Etag",
}

func NewHTTPStorage(storage gostorages.Storage, httpclient *httppkg.Client) *HTTPStorage {
	return &HTTPStorage{
		Storage:    storage,
		httpclient: httpclient,
	}
}

// Open retrieves a gostorages File from a filepath
func (s *HTTPStorage) Open(ctx context.Context, filepath string) (io.ReadCloser, error) {
	u, err := url.Parse(filepath)
	if err != nil {
		return nil, err
	}

	return s.OpenFromURL(ctx, u)
}

// OpenFromURL retrieves bytes from an url
func (s *HTTPStorage) OpenFromURL(ctx context.Context, u *url.URL) (io.ReadCloser, error) {
	body, _, err := s.OpenWithHeadersFromURL(ctx, u)
	return body, err
}

// OpenWithHeadersFromURL retrieves bytes and the headers listed in HeaderKeys from an url, with a single request
func (s *HTTPStorage) OpenWithHeadersFromURL(ctx context.Context, u *url.URL) (io.ReadCloser, map[string]string, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", u.String(), nil)
	if err != nil {
		return nil, nil, err
	}

	resp, err := s.httpclient.Do(req)
	if err != nil {
		return nil, nil, err
	}

	if resp.StatusCode == http.StatusNotFound {
		resp.Body.Close()
		return nil, nil, failure.ErrFileNotExists
	}

	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, nil, fmt.Errorf("%s [status: %d]", u.String(), resp.StatusCode)
	}

	return sizedBody{ReadCloser: resp.Body, size: resp.ContentLength}, responseHeaders(resp), nil
}

// sizedBody is a response body which knows its Content-Length, -1 when unknown:
// image.ReadAll allocates it at once.
type sizedBody struct {
	io.ReadCloser
	size int64
}

// Size returns the Content-Length of the response.
func (b sizedBody) Size() int64 {
	return b.size
}

func responseHeaders(resp *http.Response) map[string]string {
	headers := make(map[string]string)
	for _, key := range HeaderKeys {
		if value, ok := resp.Header[key]; ok && len(value) > 0 {
			headers[key] = value[0]
		}
	}
	return headers
}

// HeadersFromURL retrieves the headers from an url
func (s *HTTPStorage) HeadersFromURL(u *url.URL) (map[string]string, error) {
	req, err := http.NewRequestWithContext(context.Background(), "HEAD", u.String(), nil)
	if err != nil {
		return nil, err
	}

	resp, err := s.httpclient.Do(req)
	if err != nil {
		return nil, err
	}
	resp.Body.Close()

	return responseHeaders(resp), nil
}

// Headers returns headers from a filepath
func (s *HTTPStorage) Headers(filepath string) (map[string]string, error) {
	u, err := url.Parse(filepath)
	if err != nil {
		return nil, err
	}

	return s.HeadersFromURL(u)
}

// ModifiedTime returns the modified time from a filepath
func (s *HTTPStorage) ModifiedTime(filepath string) (time.Time, error) {
	headers, err := s.Headers(filepath)
	if err != nil {
		return time.Time{}, err
	}

	lastModified, ok := headers["Last-Modified"]
	if !ok {
		return time.Time{}, fmt.Errorf("Last-Modified header not found")
	}

	return time.Parse(constants.ModifiedTimeFormat, lastModified)
}

func (s *HTTPStorage) IsNotExist(err error) bool {
	return false
}
