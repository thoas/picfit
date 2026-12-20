package picfit_test

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/thoas/picfit/server"
	"github.com/thoas/picfit/tests"
)

func TestSourcePathOutsideTheStorage(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	dst := filepath.Join(root, "dst")
	assert.Nil(t, os.MkdirAll(src, 0o755))
	assert.Nil(t, os.MkdirAll(dst, 0o755))
	img, err := os.ReadFile("tests/fixtures/avatar.png")
	assert.Nil(t, err)
	assert.Nil(t, os.WriteFile(filepath.Join(root, "outside.png"), img, 0o644))
	assert.Nil(t, os.WriteFile(filepath.Join(src, "inside.png"), img, 0o644))

	cfg := fmt.Sprintf(`{
	  "options": {"enable_delete": true},
	  "kvstore": {"type": "cache"},
	  "storage": {"src": {"type": "fs", "location": %q}, "dst": {"type": "fs", "location": %q}}
	}`, src, dst)
	tests.Run(t, func(t *testing.T, suite *tests.Suite) {
		server, err := server.New(context.Background(), suite.Config)
		assert.Nil(t, err)
		serve := func(method, path string) *httptest.ResponseRecorder {
			req, _ := http.NewRequest(method, "http://example.com/", nil)
			req.URL.Path, req.URL.RawQuery, _ = strings.Cut(path, "?")
			res := httptest.NewRecorder()
			server.ServeHTTP(res, req)
			return res
		}

		for _, path := range []string{
			"/display?op=resize&w=10&h=10&path=../outside.png",
			"/display?op=resize&w=10&h=10&path=a/../../outside.png",
			"/display/resize/10x10/../outside.png",
		} {
			res := serve("GET", path)
			assert.Equal(t, 404, res.Code, path)
		}
		// get stores the image before answering: none is written once the test is over
		res := serve("GET", "/get?op=resize&w=10&h=10&path=inside.png")
		assert.Equal(t, 200, res.Code)

		res = serve("DELETE", "/../outside.png")
		assert.NotEqual(t, 200, res.Code)
		_, err = os.Stat(filepath.Join(root, "outside.png"))
		assert.Nil(t, err, "the file outside of the source storage was deleted")
	}, tests.WithConfig(cfg))
}

func TestRestrictedEndpointsIgnoreSpoofedForwardedFor(t *testing.T) {
	src := t.TempDir()
	config := func(trusted string) string {
		return fmt.Sprintf(`{
		  "options": {"enable_stats": true, "enable_display_body": true,
		    "allowed_ip_addresses": ["10.0.0.1"], "trusted_proxies": %s},
		  "storage": {"src": {"type": "fs", "location": %q}}
		}`, trusted, src)
	}
	request := func(server http.Handler, method, path, remote, forwarded string, body []byte) int {
		req, _ := http.NewRequest(method, "http://example.com"+path, bytes.NewReader(body))
		req.RemoteAddr = remote
		if forwarded != "" {
			req.Header.Set("X-Forwarded-For", forwarded)
		}
		res := httptest.NewRecorder()
		server.ServeHTTP(res, req)
		return res.Code
	}
	img, err := os.ReadFile("tests/fixtures/avatar.png")
	assert.Nil(t, err)
	assert.Nil(t, os.WriteFile(filepath.Join(src, "b.png"), img, 0o644))

	tests.Run(t, func(t *testing.T, suite *tests.Suite) {
		server, err := server.New(context.Background(), suite.Config)
		assert.Nil(t, err)

		// the header of a client is not trusted
		assert.Equal(t, 401, request(server, "GET", "/sys/stats", "1.2.3.4:1234", "10.0.0.1", nil))
		assert.Equal(t, 200, request(server, "GET", "/sys/stats", "10.0.0.1:1234", "", nil))

		// POST /display stores under the key of a GET: kept to the allowed addresses
		assert.Equal(t, 401, request(server, "POST", "/display?op=resize&w=10&h=10&path=a", "1.2.3.4:1234", "", img))
		assert.Equal(t, 200, request(server, "POST", "/display?op=resize&w=10&h=10&path=a", "10.0.0.1:1234", "", img))
		// GET is not restricted
		assert.Equal(t, 200, request(server, "GET", "/get?op=resize&w=10&h=10&path=b.png", "1.2.3.4:1234", "", nil))
	}, tests.WithConfig(config("[]")))

	tests.Run(t, func(t *testing.T, suite *tests.Suite) {
		server, err := server.New(context.Background(), suite.Config)
		assert.Nil(t, err)

		// the header of a trusted proxy gives the client address
		assert.Equal(t, 200, request(server, "GET", "/sys/stats", "192.168.1.5:1234", "10.0.0.1", nil))
		assert.Equal(t, 401, request(server, "GET", "/sys/stats", "192.168.1.5:1234", "1.2.3.4", nil))
		assert.Equal(t, 401, request(server, "GET", "/sys/stats", "1.2.3.4:1234", "10.0.0.1", nil))
	}, tests.WithConfig(config(`["192.168.0.0/16"]`)))
}

func TestOutputSizeIsBounded(t *testing.T) {
	src := t.TempDir()
	img, err := os.ReadFile("tests/fixtures/avatar.png")
	assert.Nil(t, err)
	assert.Nil(t, os.WriteFile(filepath.Join(src, "avatar.png"), img, 0o644))

	cfg := fmt.Sprintf(`{
	  "options": {"max_image_pixels": 1000000},
	  "storage": {"src": {"type": "fs", "location": %q}}
	}`, src)
	tests.Run(t, func(t *testing.T, suite *tests.Suite) {
		server, err := server.New(context.Background(), suite.Config)
		assert.Nil(t, err)
		display := func(query string) *httptest.ResponseRecorder {
			req, _ := http.NewRequest("GET", "http://example.com/get?path=avatar.png&op=resize&"+query, nil)
			res := httptest.NewRecorder()
			server.ServeHTTP(res, req)
			return res
		}

		assert.Equal(t, 400, display("w=20000&h=10").Code)
		assert.Equal(t, 400, display("w=10&h=20000").Code)
		assert.Equal(t, 400, display("w=4000&h=4000").Code)
		assert.Equal(t, 400, display("w=500&h=500&dpr=5").Code)
		assert.Equal(t, 200, display("w=500&h=500").Code)
	}, tests.WithConfig(cfg))
}
