package storage

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/ulule/gostorages"

	httppkg "github.com/thoas/picfit/http"
)

const lastModified = "Mon, 02 Jan 2006 15:04:05 GMT"

// newFileServer serves files by escaped path and records the requests it receives.
func newFileServer(t *testing.T, files map[string]string) (*httptest.Server, *[]string) {
	t.Helper()
	requests := &[]string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*requests = append(*requests, r.Method+" "+r.RequestURI)
		if r.URL.Path == "/broken.png" {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		content, ok := files[r.RequestURI]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Last-Modified", lastModified)
		_, _ = io.WriteString(w, content)
	}))
	t.Cleanup(server.Close)
	return server, requests
}

func newSource(t *testing.T, cfg *StorageConfig, options ...httppkg.ClientOption) *Storage {
	t.Helper()
	source, _, _, err := New(context.Background(), slog.New(slog.DiscardHandler), &Config{Source: cfg}, options...)
	if err != nil {
		t.Fatal(err)
	}
	return source
}

func TestHTTPStorageReadsFromBaseURL(t *testing.T) {
	ctx := context.Background()

	for _, tt := range []struct {
		name     string
		cfg      StorageConfig
		path     string
		expected string
	}{
		{"http+fs", StorageConfig{Type: "http+fs", Location: "/does/not/exist"}, "a/b.png", "/a/b.png"},
		{"http+s3", StorageConfig{Type: "http+s3", Region: "eu-west-1", BucketName: "bucket"}, "a/b.png", "/a/b.png"},
		{"http+s3 with a location", StorageConfig{Type: "http+s3", Region: "eu-west-1", BucketName: "bucket", Location: "media"}, "a/b.png", "/media/a/b.png"},
		{"http+dos3 with a location", StorageConfig{Type: "http+dos3", Region: "ams3", BucketName: "bucket", Location: "media"}, "a/b.png", "/media/a/b.png"},
		// characters of the file name, not of the url
		{"escaping", StorageConfig{Type: "http+fs"}, "a b?c=1#d%2e.png", "/a%20b%3Fc=1%23d%252e.png"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server, requests := newFileServer(t, map[string]string{tt.expected: "content"})
			tt.cfg.BaseURL = server.URL
			s := newSource(t, &tt.cfg)

			stat, err := s.Stat(ctx, tt.path)
			if err != nil {
				t.Fatalf("Stat: %v", err)
			}
			if stat.Size != 7 || stat.ModifiedTime.UTC().Format(http.TimeFormat) != lastModified {
				t.Errorf("Stat = %+v", stat)
			}

			body, stat, err := s.OpenWithStat(ctx, tt.path)
			if err != nil {
				t.Fatalf("OpenWithStat: %v", err)
			}
			defer body.Close()
			if content, err := io.ReadAll(body); err != nil || string(content) != "content" {
				t.Errorf("OpenWithStat = %q, %v", content, err)
			}
			if stat.Size != 7 || stat.ModifiedTime.UTC().Format(http.TimeFormat) != lastModified {
				t.Errorf("OpenWithStat = %+v", stat)
			}

			opened, err := s.Open(ctx, tt.path)
			if err != nil {
				t.Fatalf("Open: %v", err)
			}
			opened.Close()

			expected := []string{"HEAD " + tt.expected, "GET " + tt.expected, "GET " + tt.expected}
			if !slices.Equal(*requests, expected) {
				t.Errorf("requests = %q, expected %q", *requests, expected)
			}
		})
	}
}

func TestHTTPStorageErrors(t *testing.T) {
	ctx := context.Background()
	server, requests := newFileServer(t, nil)
	s := newSource(t, &StorageConfig{Type: "http+fs", BaseURL: server.URL + "/media/"})

	if _, err := s.Stat(ctx, "missing.png"); !errors.Is(err, gostorages.ErrNotExist) {
		t.Errorf("Stat: error = %v", err)
	}
	if _, err := s.Open(ctx, "missing.png"); !errors.Is(err, gostorages.ErrNotExist) {
		t.Errorf("Open: error = %v", err)
	}
	if _, _, err := s.OpenWithStat(ctx, "missing.png"); !errors.Is(err, gostorages.ErrNotExist) {
		t.Errorf("OpenWithStat: error = %v", err)
	}

	// no request leaves base_url
	*requests = nil
	if _, _, err := s.OpenWithStat(ctx, "../secret.png"); !errors.Is(err, ErrInvalidPath) {
		t.Errorf("OpenWithStat: error = %v", err)
	}
	if len(*requests) != 0 {
		t.Errorf("requests = %q", *requests)
	}

	// a server error does not mean that the file does not exist
	s = newSource(t, &StorageConfig{Type: "http+fs", BaseURL: server.URL})
	if _, _, err := s.OpenWithStat(ctx, "broken.png"); err == nil || errors.Is(err, gostorages.ErrNotExist) {
		t.Errorf("OpenWithStat: error = %v", err)
	}
}

func TestHTTPStorageWritesToLocation(t *testing.T) {
	ctx := context.Background()
	location := t.TempDir()
	server, requests := newFileServer(t, nil)
	s := newSource(t, &StorageConfig{Type: "http+fs", BaseURL: server.URL, Location: location})

	if err := s.Save(ctx, bytes.NewReader([]byte("x")), "a/b.png"); err != nil {
		t.Fatal(err)
	}
	// location is applied once
	file := filepath.Join(location, "a", "b.png")
	if content, err := os.ReadFile(file); err != nil || string(content) != "x" {
		t.Fatalf("ReadFile = %q, %v", content, err)
	}
	if url := s.URL("a/b.png"); url != server.URL+"/a/b.png" {
		t.Errorf("URL = %q", url)
	}
	if err := s.Delete(ctx, "a/b.png"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Errorf("the file was not deleted: %v", err)
	}
	if len(*requests) != 0 {
		t.Errorf("requests = %q", *requests)
	}
}

func TestHTTPStorageConfig(t *testing.T) {
	ctx := context.Background()
	log := slog.New(slog.DiscardHandler)

	for _, baseURL := range []string{"", "media.example.com", "ftp://media.example.com", "http://"} {
		cfg := &Config{Source: &StorageConfig{Type: "http+fs", BaseURL: baseURL}}
		if _, _, _, err := New(ctx, log, cfg); err == nil {
			t.Errorf("New with base_url %q: an error is expected", baseURL)
		}
	}

	// the same configuration creates the same storages again
	cfg := &StorageConfig{Type: "http+fs", BaseURL: "http://media.example.com"}
	newSource(t, cfg)
	if cfg.Type != "http+fs" {
		t.Errorf("Type = %q", cfg.Type)
	}
}

func TestHTTPStorageClientOptions(t *testing.T) {
	var userAgent string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userAgent = r.UserAgent()
		if r.URL.Path == "/slow.png" {
			select {
			case <-r.Context().Done():
			case <-time.After(5 * time.Second):
			}
		}
	}))
	defer server.Close()

	s := newSource(t, &StorageConfig{Type: "http+fs", BaseURL: server.URL},
		httppkg.WithUserAgent("picfit/test"), httppkg.WithClientTimeout(200*time.Millisecond))
	if _, err := s.Stat(context.Background(), "a.png"); err != nil || userAgent != "picfit/test" {
		t.Errorf("Stat: User-Agent = %q, error = %v", userAgent, err)
	}
	if _, err := s.Stat(context.Background(), "slow.png"); err == nil {
		t.Error("Stat: a timeout is expected")
	}
}
