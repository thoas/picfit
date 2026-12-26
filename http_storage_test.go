package picfit_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/thoas/picfit/server"
	"github.com/thoas/picfit/tests"
)

// The configuration of the issue 41: sources served over HTTP, generated images on the file system.
func TestSourceFromBaseURL(t *testing.T) {
	var requests []string
	images := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.Method+" "+r.URL.Path)
		switch r.URL.Path {
		case "/media/avatar.png":
			img, err := os.ReadFile("tests/fixtures/avatar.png")
			assert.Nil(t, err)
			_, _ = w.Write(img)
		case "/media/broken.png":
			w.WriteHeader(http.StatusInternalServerError)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer images.Close()

	location := t.TempDir()
	cfg := fmt.Sprintf(`{
	  "kvstore": {"type": "cache"},
	  "options": {"enable_delete": true},
	  "storage": {
	    "src": {"type": "http+fs", "base_url": "%s/media", "location": %q},
	    "dst": {"type": "fs", "location": %q}
	  }
	}`, images.URL, location, location)

	tests.Run(t, func(t *testing.T, suite *tests.Suite) {
		server, err := server.New(context.Background(), suite.Config)
		assert.Nil(t, err)
		do := func(method, path string) *httptest.ResponseRecorder {
			requests = nil
			req, _ := http.NewRequest(method, "http://example.com"+path, nil)
			res := httptest.NewRecorder()
			server.ServeHTTP(res, req)
			return res
		}

		res := do("GET", "/get?op=resize&w=10&h=10&path=avatar.png")
		assert.Equal(t, 200, res.Code)
		assert.Equal(t, []string{"GET /media/avatar.png"}, requests)
		generated, err := filepath.Glob(filepath.Join(location, "*.png"))
		assert.Nil(t, err)
		assert.Len(t, generated, 1)

		// the generated image comes from the destination storage
		res = do("GET", "/display?op=resize&w=10&h=10&path=avatar.png")
		assert.Equal(t, 200, res.Code)
		assert.Equal(t, "image/png", res.Header().Get("Content-Type"))
		assert.Empty(t, requests)

		// without processing, the source has no Last-Modified header to forward
		res = do("GET", "/display?op=noop&path=avatar.png")
		assert.Equal(t, 200, res.Code)
		assert.Empty(t, res.Header().Get("Last-Modified"))

		assert.Equal(t, 404, do("GET", "/display?op=resize&w=10&h=10&path=missing.png").Code)
		assert.Equal(t, 502, do("GET", "/display?op=resize&w=10&h=10&path=broken.png").Code)

		// served by base_url, but not in location
		assert.Equal(t, 404, do("DELETE", "/avatar.png").Code)
	}, tests.WithConfig(cfg))
}
