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

func TestSourceWithoutStorage(t *testing.T) {
	tests.Run(t, func(t *testing.T, suite *tests.Suite) {
		server, err := server.New(context.Background(), suite.Config)
		assert.Nil(t, err)

		// without source storage a path does not exist: it panicked on a nil stream
		for _, path := range []string{"/display", "/get", "/redirect"} {
			req, _ := http.NewRequest("GET", "http://example.com"+path+"?op=resize&w=10&h=10&path=a.png", nil)
			res := httptest.NewRecorder()
			server.ServeHTTP(res, req)
			assert.Equal(t, 404, res.Code, path)
		}
	}, tests.WithConfig(`{}`))
}

func TestPurgedImageIsProcessedAgain(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	img, err := os.ReadFile("tests/fixtures/avatar.png")
	assert.Nil(t, err)
	assert.Nil(t, os.WriteFile(filepath.Join(src, "avatar.png"), img, 0o644))

	cfg := fmt.Sprintf(`{
	  "kvstore": {"type": "cache"},
	  "storage": {"src": {"type": "fs", "location": %q}, "dst": {"type": "fs", "location": %q}}
	}`, src, dst)
	tests.Run(t, func(t *testing.T, suite *tests.Suite) {
		server, err := server.New(context.Background(), suite.Config)
		assert.Nil(t, err)
		get := func() *httptest.ResponseRecorder {
			req, _ := http.NewRequest("GET", "http://example.com/get?op=resize&w=10&h=10&path=avatar.png", nil)
			res := httptest.NewRecorder()
			server.ServeHTTP(res, req)
			return res
		}

		res := get()
		assert.Equal(t, 200, res.Code)
		files := 0
		assert.Nil(t, filepath.WalkDir(dst, func(_ string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				files++
			}
			return err
		}))
		assert.Equal(t, 1, files)

		// the generated image is purged from the destination storage, its key stays in the store
		assert.Nil(t, os.RemoveAll(dst))
		assert.Nil(t, os.MkdirAll(dst, 0o755))

		req, _ := http.NewRequest("GET", "http://example.com/display?op=resize&w=10&h=10&path=avatar.png", nil)
		res = httptest.NewRecorder()
		server.ServeHTTP(res, req)
		assert.Equal(t, 200, res.Code, res.Body.String())
		assert.Equal(t, "image/png", res.Header().Get("Content-Type"))

		// generated again, and stored before the test is over
		res = get()
		assert.Equal(t, 200, res.Code)
	}, tests.WithConfig(cfg))
}
