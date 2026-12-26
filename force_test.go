package picfit_test

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/thoas/picfit/config"
	"github.com/thoas/picfit/server"
)

func TestStoredImageOfAURLIsProcessedAgain(t *testing.T) {
	img, err := os.ReadFile("tests/fixtures/avatar.png")
	require.NoError(t, err)
	downloads := 0
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		downloads++
		w.Header().Set("Content-Type", "image/png")
		w.Write(img)
	}))
	defer source.Close()

	for name, query := range map[string]string{
		"url":     "url=" + source.URL + "/avatar.png",
		"url_b64": "url_b64=" + base64.RawURLEncoding.EncodeToString([]byte(source.URL+"/avatar.png")),
	} {
		t.Run(name, func(t *testing.T) {
			dst := t.TempDir()
			cfg, err := config.LoadFromContent(fmt.Sprintf(
				`{"kvstore": {"type": "cache"}, "storage": {"src": {"type": "fs", "location": %q}}}`, dst))
			require.NoError(t, err)
			srv, err := server.New(context.Background(), cfg)
			require.NoError(t, err)
			// get stores the image before its response
			get := func(options string) int {
				res := httptest.NewRecorder()
				srv.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/get?op=resize&w=10&"+query+options, nil))
				return res.Code
			}

			downloads = 0
			require.Equal(t, http.StatusOK, get(""))
			require.Equal(t, http.StatusOK, get(""))
			require.Equal(t, 1, downloads, "the stored image is used")

			assert.Equal(t, http.StatusOK, get("&force=1"))
			assert.Equal(t, 2, downloads)

			// the generated images are purged, their key stays in the store
			require.NoError(t, os.RemoveAll(dst))
			res := httptest.NewRecorder()
			srv.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/display?op=resize&w=10&"+query, nil))
			assert.Equal(t, http.StatusOK, res.Code)
			assert.Equal(t, 3, downloads)
			// stored after the response
			require.Eventually(t, func() bool {
				files, err := os.ReadDir(dst)
				return err == nil && len(files) == 1 && !strings.HasPrefix(files[0].Name(), ".")
			}, 5*time.Second, 5*time.Millisecond)
		})
	}
}
