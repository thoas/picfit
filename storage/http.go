package storage

import (
	"context"
	"errors"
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

// HTTPStorage wraps a storage: files are read over HTTP, and written to or deleted from the storage.
type HTTPStorage struct {
	gostorages.Storage
	httpclient *httppkg.Client
	// baseURL is the URL the paths are relative to, nil when they are URLs themselves.
	baseURL *url.URL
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

// newHTTPStorageFromBaseURL returns an HTTPStorage which reads the files of storage from baseURL.
func newHTTPStorageFromBaseURL(storage gostorages.Storage, httpclient *httppkg.Client, baseURL string) (*HTTPStorage, error) {
	u, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("invalid base_url: %w", err)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("invalid base_url %q: an http or https URL is expected", baseURL)
	}

	s := NewHTTPStorage(storage, httpclient)
	s.baseURL = u
	return s, nil
}

// fileURL returns the URL a file is read from.
func (s *HTTPStorage) fileURL(filepath string) (*url.URL, error) {
	if s.baseURL == nil {
		return url.Parse(filepath)
	}
	// JoinPath expects an escaped path: "?", "#" and "%" are characters of the file name
	return s.baseURL.JoinPath((&url.URL{Path: filepath}).EscapedPath()), nil
}

// Open retrieves a gostorages File from a filepath
func (s *HTTPStorage) Open(ctx context.Context, filepath string) (io.ReadCloser, error) {
	body, _, err := s.OpenWithStat(ctx, filepath)
	return body, err
}

// OpenWithStat retrieves a file and its metadata from a filepath, with a single request
func (s *HTTPStorage) OpenWithStat(ctx context.Context, filepath string) (io.ReadCloser, *gostorages.Stat, error) {
	u, err := s.fileURL(filepath)
	if err != nil {
		return nil, nil, err
	}

	resp, err := s.do(ctx, http.MethodGet, u)
	if err != nil {
		return nil, nil, storageError(err)
	}

	return sizedBody{ReadCloser: resp.Body, size: resp.ContentLength}, responseStat(resp), nil
}

// Stat retrieves the metadata of a file from a filepath, without its content
func (s *HTTPStorage) Stat(ctx context.Context, filepath string) (*gostorages.Stat, error) {
	u, err := s.fileURL(filepath)
	if err != nil {
		return nil, err
	}

	resp, err := s.do(ctx, http.MethodHead, u)
	if err != nil {
		return nil, storageError(err)
	}
	resp.Body.Close()

	return responseStat(resp), nil
}

// storageError makes a missing file match gostorages.ErrNotExist, as with the other storages.
func storageError(err error) error {
	if errors.Is(err, failure.ErrFileNotExists) {
		return fmt.Errorf("%w: %w", gostorages.ErrNotExist, err)
	}
	return err
}

// responseStat returns the metadata of a response, ModifiedTime is zero without a valid Last-Modified header.
func responseStat(resp *http.Response) *gostorages.Stat {
	stat := &gostorages.Stat{Size: resp.ContentLength}
	if modified, err := http.ParseTime(resp.Header.Get("Last-Modified")); err == nil {
		stat.ModifiedTime = modified
	}
	return stat
}

// OpenFromURL retrieves bytes from an url
func (s *HTTPStorage) OpenFromURL(ctx context.Context, u *url.URL) (io.ReadCloser, error) {
	body, _, err := s.OpenWithHeadersFromURL(ctx, u)
	return body, err
}

// OpenWithHeadersFromURL retrieves bytes and the headers listed in HeaderKeys from an url, with a single request
func (s *HTTPStorage) OpenWithHeadersFromURL(ctx context.Context, u *url.URL) (io.ReadCloser, map[string]string, error) {
	resp, err := s.do(ctx, http.MethodGet, u)
	if err != nil {
		return nil, nil, err
	}

	return sizedBody{ReadCloser: resp.Body, size: resp.ContentLength}, responseHeaders(resp), nil
}

// do sends a request, a response other than 200 is an error
func (s *HTTPStorage) do(ctx context.Context, method string, u *url.URL) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, u.String(), nil)
	if err != nil {
		return nil, err
	}

	resp, err := s.httpclient.Do(req)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode == http.StatusNotFound {
		resp.Body.Close()
		return nil, failure.ErrFileNotExists
	}

	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("%s [status: %d]", u.String(), resp.StatusCode)
	}

	return resp, nil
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
	u, err := s.fileURL(filepath)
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
