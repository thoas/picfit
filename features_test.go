package picfit_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	stdimage "image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/thoas/picfit"
	"github.com/thoas/picfit/config"
	"github.com/thoas/picfit/engine/backend"
	"github.com/thoas/picfit/server"
	"github.com/thoas/picfit/signature"
	"github.com/thoas/picfit/tests"
)

const vipsBackends = `"backends": {
	"vips": {"weight": 0, "mimetypes": ["image/jpeg", "image/png", "image/webp", "image/avif", "image/gif"]},
	"goimage": {"weight": 1, "mimetypes": ["image/jpeg", "image/png", "image/webp", "image/avif", "image/gif", "image/bmp"]}
}`

// serve runs a request against a picfit server built from the config.
func serve(t *testing.T, content string, location string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var res *httptest.ResponseRecorder
	tests.Run(t, func(t *testing.T, suite *tests.Suite) {
		request, err := http.NewRequest("GET", location, nil)
		require.NoError(t, err)
		for k, v := range headers {
			request.Header.Set(k, v)
		}

		srv, err := server.New(context.Background(), suite.Config)
		require.NoError(t, err)

		res = httptest.NewRecorder()
		srv.ServeHTTP(res, request)
	}, tests.WithConfig(content))
	return res
}

func TestAutoFormat(t *testing.T) {
	ts := tests.NewImageServer()
	defer ts.Close()

	content := `{"port": 3001, "engine": {"auto_formats": ["avif", "webp"]}}`
	location := fmt.Sprintf("http://example.com/display?url=%s/avatar.png&w=50&h=50&op=resize", ts.URL)

	for _, tt := range []struct {
		name        string
		location    string
		accept      string
		contentType string
		vary        bool
	}{
		{"webp", location, "image/webp,*/*", "image/webp", true},
		{"avif first", location, "image/avif,image/webp,*/*", "image/avif", true},
		{"not accepted", location, "*/*", "image/png", true},
		{"explicit fmt", location + "&fmt=jpg", "image/webp,*/*", "image/jpeg", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			res := serve(t, content, tt.location, map[string]string{"Accept": tt.accept})
			require.Equal(t, http.StatusOK, res.Code, res.Body.String())
			assert.Equal(t, tt.contentType, res.Header().Get("Content-Type"))
			if tt.vary {
				assert.Equal(t, "Accept", res.Header().Get("Vary"))
			} else {
				assert.Empty(t, res.Header().Get("Vary"))
			}
		})
	}

	t.Run("unknown format", func(t *testing.T) {
		cfg, err := config.LoadFromContent(`{"port": 3001, "engine": {"auto_formats": ["bpg"]}}`)
		require.NoError(t, err)
		_, err = picfit.NewProcessor(context.Background(), cfg)
		assert.ErrorContains(t, err, "auto_formats")
	})
}

func TestResizingParameters(t *testing.T) {
	ts := tests.NewImageServer()
	defer ts.Close()

	content := `{"port": 3001, "engine": {` + vipsBackends + `}}`
	base := fmt.Sprintf("http://example.com/display?url=%s/schwarzy.jpg", ts.URL)

	for _, tt := range []struct {
		name   string
		query  string
		status int
		width  int
		height int
	}{
		{"dpr", "&op=resize&w=50&dpr=2", http.StatusOK, 100, 0},
		{"thumbnail with gravity", "&op=thumbnail&w=50&h=50&gravity=north", http.StatusOK, 50, 50},
		{"smart thumbnail", "&op=thumbnail&w=50&h=50&gravity=smart", http.StatusOK, 50, 50},
		{"focal point", "&op=thumbnail&w=50&h=50&focal=0.2,0.8", http.StatusOK, 50, 50},
		{"fit with extend", "&op=fit&w=100&h=100&extend=1&bg=ff0000", http.StatusOK, 100, 100},
	} {
		t.Run(tt.name, func(t *testing.T) {
			res := serve(t, content, base+tt.query, nil)
			require.Equal(t, tt.status, res.Code, res.Body.String())
			cfg, _, err := stdimage.DecodeConfig(bytes.NewReader(res.Body.Bytes()))
			require.NoError(t, err)
			assert.Equal(t, tt.width, cfg.Width)
			if tt.height > 0 {
				assert.Equal(t, tt.height, cfg.Height)
			}
		})
	}

	for _, query := range []string{
		"&op=thumbnail&w=50&h=50&gravity=up",
		"&op=thumbnail&w=50&h=50&focal=2,0",
		"&op=fit&w=50&h=50&extend=1&bg=red",
		"&op=resize&w=50&dpr=10",
	} {
		t.Run("invalid "+query, func(t *testing.T) {
			res := serve(t, content, base+query, nil)
			assert.Equal(t, http.StatusBadRequest, res.Code, res.Body.String())
		})
	}
}

func TestNewSourceFormats(t *testing.T) {
	ts := tests.NewImageServer()
	defer ts.Close()

	content := `{"port": 3001, "options": {"max_image_pixels": 1000000}, "engine": {` + vipsBackends + `}}`
	for _, fixture := range []string{"schwarzy.heic", "schwarzy.tiff"} {
		t.Run(fixture, func(t *testing.T) {
			res := serve(t, content, fmt.Sprintf("http://example.com/display?url=%s/%s&op=resize&w=50", ts.URL, fixture), nil)
			require.Equal(t, http.StatusOK, res.Code, res.Body.String())
			// heic and tiff cannot be written back, the default format is used
			assert.Equal(t, "image/png", res.Header().Get("Content-Type"))
			cfg, _, err := stdimage.DecodeConfig(bytes.NewReader(res.Body.Bytes()))
			require.NoError(t, err)
			assert.Equal(t, 50, cfg.Width)
		})
	}

	t.Run("svg requires untrusted_formats", func(t *testing.T) {
		location := fmt.Sprintf("http://example.com/display?url=%s/logo.svg&op=resize&w=60&fmt=png", ts.URL)
		res := serve(t, content, location, nil)
		assert.Equal(t, http.StatusUnprocessableEntity, res.Code, "no backend reads svg")

		enabled := `{"port": 3001, "engine": {"backends": {"vips": {"mimetypes": ["image/png"], "untrusted_formats": ["svg"]}}}}`
		defer func() { require.NoError(t, backend.BlockVipsFormats([]string{"svg"})) }()
		res = serve(t, enabled, location, nil)
		require.Equal(t, http.StatusOK, res.Code, res.Body.String())
		cfg, _, err := stdimage.DecodeConfig(bytes.NewReader(res.Body.Bytes()))
		require.NoError(t, err)
		assert.Equal(t, 60, cfg.Width)
	})
}

func TestSourceLimits(t *testing.T) {
	ts := tests.NewImageServer()
	defer ts.Close()

	for _, tt := range []struct {
		name    string
		options string
		fixture string
		status  int
	}{
		// avatar.png is 41 KB, giphy.gif has 37 frames
		{"file size under the limit", `"max_source_file_size": 100000`, "avatar.png", http.StatusOK},
		{"file size over the limit", `"max_source_file_size": 1000`, "avatar.png", http.StatusBadRequest},
		{"frames under the limit", `"max_animation_frames": 50`, "giphy.gif", http.StatusOK},
		{"frames over the limit", `"max_animation_frames": 10`, "giphy.gif", http.StatusBadRequest},
		{"frames of a still image", `"max_animation_frames": 1`, "avatar.png", http.StatusOK},
		{"wildcard host not allowed", `"allowed_source_hosts": ["*.example.com"]`, "avatar.png", http.StatusBadRequest},
	} {
		t.Run(tt.name, func(t *testing.T) {
			content := fmt.Sprintf(`{"port": 3001, "options": {%s}}`, tt.options)
			res := serve(t, content, fmt.Sprintf("http://example.com/display?url=%s/%s&op=resize&w=50", ts.URL, tt.fixture), nil)
			assert.Equal(t, tt.status, res.Code, res.Body.String())
		})
	}
}

func TestPresets(t *testing.T) {
	ts := tests.NewImageServer()
	defer ts.Close()

	content := `{"port": 3001, "engine": {` + vipsBackends + `}, "options": {"presets": {
		"thumb": "op=thumbnail&w=60&h=40",
		"Square": "w=30&h=30",
		"webp": "fmt=webp"
	}}}`
	base := fmt.Sprintf("http://example.com/display?url=%s/schwarzy.jpg", ts.URL)

	for _, tt := range []struct {
		name        string
		query       string
		width       int
		height      int
		contentType string
	}{
		{"preset", "&preset=thumb", 60, 40, "image/jpeg"},
		{"request parameters win", "&preset=thumb&w=20", 20, 40, "image/jpeg"},
		{"later presets win", "&preset=thumb,square", 30, 30, "image/jpeg"},
		{"case insensitive, with format", "&preset=thumb,SQUARE,webp", 30, 30, "image/webp"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			res := serve(t, content, base+tt.query, nil)
			require.Equal(t, http.StatusOK, res.Code, res.Body.String())
			assert.Equal(t, tt.contentType, res.Header().Get("Content-Type"))
			cfg, _, err := stdimage.DecodeConfig(bytes.NewReader(res.Body.Bytes()))
			require.NoError(t, err)
			assert.Equal(t, tt.width, cfg.Width)
			assert.Equal(t, tt.height, cfg.Height)
		})
	}

	t.Run("signed", func(t *testing.T) {
		content := `{"port": 3001, "secret_key": "dummy", "options": {"presets": {"thumb": "op=thumbnail&w=60&h=40"}}}`
		values := url.Values{"url": {ts.URL + "/schwarzy.jpg"}, "preset": {"thumb"}}
		values.Set("sig", signature.Sign("dummy", values.Encode()))
		res := serve(t, content, "http://example.com/display?"+values.Encode(), nil)
		require.Equal(t, http.StatusOK, res.Code, res.Body.String())

		values.Set("preset", "other")
		res = serve(t, content, "http://example.com/display?"+values.Encode(), nil)
		assert.Equal(t, http.StatusUnauthorized, res.Code)
	})

	t.Run("unknown preset", func(t *testing.T) {
		res := serve(t, content, base+"&preset=large", nil)
		assert.Equal(t, http.StatusBadRequest, res.Code)
		assert.Contains(t, res.Body.String(), "large")
	})

	t.Run("reserved parameter", func(t *testing.T) {
		cfg, err := config.LoadFromContent(`{"port": 3001, "options": {"presets": {"bad": "url=http://example.com/a.png"}}}`)
		require.NoError(t, err)
		_, err = server.New(context.Background(), cfg)
		assert.ErrorContains(t, err, "presets")
	})
}

func TestClientHints(t *testing.T) {
	ts := tests.NewImageServer()
	defer ts.Close()

	content := `{"port": 3001, "engine": {` + vipsBackends + `}, "options": {"enable_client_hints": true}}`
	base := fmt.Sprintf("http://example.com/display?url=%s/schwarzy.jpg&op=resize", ts.URL)

	for _, tt := range []struct {
		name    string
		query   string
		headers map[string]string
		width   int
	}{
		{"dpr hint", "&w=50", map[string]string{"Sec-CH-DPR": "2"}, 100},
		{"legacy dpr hint", "&w=50", map[string]string{"DPR": "1.5"}, 75},
		{"dpr parameter wins", "&w=50&dpr=1", map[string]string{"Sec-CH-DPR": "2"}, 50},
		{"width hint", "", map[string]string{"Sec-CH-Width": "120", "Sec-CH-DPR": "2"}, 120},
		{"width parameter wins", "&w=40", map[string]string{"Sec-CH-Width": "120"}, 40},
		{"invalid hint", "&w=50", map[string]string{"Sec-CH-DPR": "abc"}, 50},
	} {
		t.Run(tt.name, func(t *testing.T) {
			res := serve(t, content, base+tt.query, tt.headers)
			require.Equal(t, http.StatusOK, res.Code, res.Body.String())
			assert.Contains(t, res.Header().Get("Accept-CH"), "Sec-CH-DPR")
			assert.Contains(t, res.Header().Get("Vary"), "Sec-CH-Width")
			cfg, _, err := stdimage.DecodeConfig(bytes.NewReader(res.Body.Bytes()))
			require.NoError(t, err)
			assert.Equal(t, tt.width, cfg.Width)
		})
	}

	t.Run("disabled", func(t *testing.T) {
		content := `{"port": 3001, "engine": {` + vipsBackends + `}}`
		res := serve(t, content, base+"&w=50", map[string]string{"Sec-CH-DPR": "2"})
		require.Equal(t, http.StatusOK, res.Code, res.Body.String())
		assert.Empty(t, res.Header().Get("Accept-CH"))
		cfg, _, err := stdimage.DecodeConfig(bytes.NewReader(res.Body.Bytes()))
		require.NoError(t, err)
		assert.Equal(t, 50, cfg.Width)
	})
}

func TestFallbackImage(t *testing.T) {
	ts := tests.NewImageServer()
	defer ts.Close()

	content := `{"port": 3001, "engine": {` + vipsBackends + `}, "options": {"fallback_image": {"path": "tests/fixtures/avatar.png", "status_code": 404}}}`

	t.Run("missing source", func(t *testing.T) {
		location := fmt.Sprintf("http://example.com/display?url=%s/missing.jpg&op=resize&w=40&fmt=webp", ts.URL)
		res := serve(t, content, location, nil)
		require.Equal(t, http.StatusNotFound, res.Code, res.Body.String())
		assert.Equal(t, "image/webp", res.Header().Get("Content-Type"))
		assert.Equal(t, "no-cache", res.Header().Get("Cache-Control"))
		assert.Empty(t, res.Header().Get("ETag"))
		cfg, _, err := stdimage.DecodeConfig(bytes.NewReader(res.Body.Bytes()))
		require.NoError(t, err)
		assert.Equal(t, 40, cfg.Width)
	})

	t.Run("existing source", func(t *testing.T) {
		location := fmt.Sprintf("http://example.com/display?url=%s/schwarzy.jpg&op=resize&w=40", ts.URL)
		res := serve(t, content, location, nil)
		require.Equal(t, http.StatusOK, res.Code, res.Body.String())
		assert.NotEmpty(t, res.Header().Get("ETag"))
	})

	t.Run("not on get", func(t *testing.T) {
		location := fmt.Sprintf("http://example.com/get?url=%s/missing.jpg&op=resize&w=40", ts.URL)
		res := serve(t, content, location, nil)
		assert.NotEqual(t, http.StatusOK, res.Code)
	})

	t.Run("without fallback", func(t *testing.T) {
		location := fmt.Sprintf("http://example.com/display?url=%s/missing.jpg&op=resize&w=40", ts.URL)
		res := serve(t, `{"port": 3001}`, location, nil)
		assert.NotEqual(t, http.StatusOK, res.Code)
	})

	for name, content := range map[string]string{
		"missing file":   `{"port": 3001, "options": {"fallback_image": {"path": "tests/fixtures/nope.png"}}}`,
		"unknown format": `{"port": 3001, "options": {"fallback_image": {"path": "README.md"}}}`,
		"invalid status": `{"port": 3001, "options": {"fallback_image": {"path": "tests/fixtures/avatar.png", "status_code": 99}}}`,
	} {
		t.Run(name, func(t *testing.T) {
			cfg, err := config.LoadFromContent(content)
			require.NoError(t, err)
			_, err = picfit.NewProcessor(context.Background(), cfg)
			assert.ErrorContains(t, err, "fallback_image")
		})
	}
}

// slowImageServer serves the fixtures after delay and counts the downloads.
func slowImageServer(delay time.Duration, downloads *atomic.Int32) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			downloads.Add(1)
		}
		select {
		case <-time.After(delay):
		case <-r.Context().Done():
			return
		}
		switch r.URL.Path {
		case "/error":
			w.WriteHeader(http.StatusInternalServerError)
		default:
			http.ServeFile(w, r, "tests/fixtures"+r.URL.Path)
		}
	}))
}

func TestErrors(t *testing.T) {
	ts := tests.NewImageServer()
	defer ts.Close()
	var downloads atomic.Int32
	slow := slowImageServer(2*time.Second, &downloads)
	defer slow.Close()

	content := `{"port": 3001, "engine": {` + vipsBackends + `}, "options": {"source_timeout": 1}}`
	for _, tt := range []struct {
		name     string
		location string
		status   int
		body     string
	}{
		{"source error status", fmt.Sprintf("/display?url=%s/missing.jpg&op=resize&w=50", ts.URL), http.StatusBadGateway, "Source image cannot be retrieved"},
		{"source unreachable", "/display?url=http://127.0.0.1:1/a.jpg&op=resize&w=50", http.StatusBadGateway, "Source image cannot be retrieved"},
		{"source timeout", fmt.Sprintf("/display?url=%s/schwarzy.jpg&op=resize&w=50", slow.URL), http.StatusGatewayTimeout, "Source image retrieval timed out"},
		{"corrupt image", fmt.Sprintf("/display?url=%s/corrupt.jpg&op=resize&w=50", ts.URL), http.StatusUnprocessableEntity, "Image cannot be processed"},
		{"unknown format", fmt.Sprintf("/display?url=%s/schwarzy.jpg&op=resize&w=50&fmt=bpg", ts.URL), http.StatusBadRequest, "fmt"},
		{"quality", fmt.Sprintf("/display?url=%s/schwarzy.jpg&op=resize&w=50&q=200", ts.URL), http.StatusBadRequest, "q"},
		{"width", fmt.Sprintf("/display?url=%s/schwarzy.jpg&op=resize&w=abc", ts.URL), http.StatusBadRequest, "w"},
		{"flip without position", fmt.Sprintf("/display?url=%s/schwarzy.jpg&op=flip", ts.URL), http.StatusBadRequest, "pos"},
		{"flip position", fmt.Sprintf("/display?url=%s/schwarzy.jpg&op=flip&pos=x", ts.URL), http.StatusBadRequest, "flip"},
		{"rotate degree", fmt.Sprintf("/display?url=%s/schwarzy.jpg&op=rotate&deg=45", ts.URL), http.StatusBadRequest, "degree"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			res := serve(t, content, "http://example.com"+tt.location, nil)
			assert.Equal(t, tt.status, res.Code, res.Body.String())
			assert.Contains(t, res.Body.String(), tt.body)
			assert.NotContains(t, res.Body.String(), "127.0.0.1", "the response does not leak the source url")
		})
	}
}

func TestCoalescedRequests(t *testing.T) {
	var downloads atomic.Int32
	slow := slowImageServer(300*time.Millisecond, &downloads)
	defer slow.Close()

	content := `{"port": 3001, "engine": {` + vipsBackends + `}}`
	location := fmt.Sprintf("http://example.com/display?url=%s/schwarzy.jpg&op=resize&w=50", slow.URL)
	tests.Run(t, func(t *testing.T, suite *tests.Suite) {
		srv, err := server.New(context.Background(), suite.Config)
		require.NoError(t, err)

		var wg sync.WaitGroup
		for range 8 {
			wg.Go(func() {
				request, err := http.NewRequest(http.MethodGet, location, nil)
				require.NoError(t, err)
				res := httptest.NewRecorder()
				srv.ServeHTTP(res, request)
				assert.Equal(t, http.StatusOK, res.Code, res.Body.String())
				cfg, _, err := stdimage.DecodeConfig(bytes.NewReader(res.Body.Bytes()))
				if assert.NoError(t, err) {
					assert.Equal(t, 50, cfg.Width)
				}
			})
		}
		wg.Wait()
	}, tests.WithConfig(content))

	assert.Equal(t, int32(1), downloads.Load(), "the identical requests share one download")
}

func TestCacheControl(t *testing.T) {
	ts := tests.NewImageServer()
	defer ts.Close()
	location := fmt.Sprintf("http://example.com/display?url=%s/schwarzy.jpg&op=resize&w=50", ts.URL)

	res := serve(t, `{"port": 3001}`, location, nil)
	require.Equal(t, http.StatusOK, res.Code)
	assert.Equal(t, "must-revalidate", res.Header().Get("Cache-Control"))

	res = serve(t, `{"port": 3001, "options": {"cache_control": "public, max-age=31536000, immutable"}}`, location, nil)
	require.Equal(t, http.StatusOK, res.Code)
	assert.Equal(t, "public, max-age=31536000, immutable", res.Header().Get("Cache-Control"))
}

func TestOnlyPresets(t *testing.T) {
	ts := tests.NewImageServer()
	defer ts.Close()

	content := `{"port": 3001, "options": {"only_presets": true, "presets": {"thumb": "op=thumbnail&w=60&h=40"}}}`
	base := fmt.Sprintf("http://example.com/display?url=%s/schwarzy.jpg", ts.URL)

	res := serve(t, content, base+"&preset=thumb", nil)
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())

	for _, query := range []string{"&preset=thumb&w=100", "&op=resize&w=100"} {
		res := serve(t, content, base+query, nil)
		assert.Equal(t, http.StatusBadRequest, res.Code, query)
	}

	cfg, err := config.LoadFromContent(`{"port": 3001, "options": {"only_presets": true}}`)
	require.NoError(t, err)
	_, err = server.New(context.Background(), cfg)
	assert.ErrorContains(t, err, "only_presets")
}

func TestSignatureAlgorithms(t *testing.T) {
	ts := tests.NewImageServer()
	defer ts.Close()

	query := url.Values{"url": {ts.URL + "/schwarzy.jpg"}, "op": {"resize"}, "w": {"50"}}.Encode()
	sha1Location := "http://example.com/display?" + query + "&sig=" + signature.SignWith(signature.SHA1, "secret", query)
	sha256Location := "http://example.com/display?" + query + "&sig=" + signature.SignWith(signature.SHA256, "secret", query)

	for _, tt := range []struct {
		name     string
		content  string
		location string
		status   int
	}{
		{"sha1 by default", `{"port": 3001, "secret_key": "secret"}`, sha1Location, http.StatusOK},
		{"sha256 by default", `{"port": 3001, "secret_key": "secret"}`, sha256Location, http.StatusOK},
		{"sha256 only", `{"port": 3001, "secret_key": "secret", "options": {"signature_algorithms": ["sha256"]}}`, sha256Location, http.StatusOK},
		{"sha1 refused", `{"port": 3001, "secret_key": "secret", "options": {"signature_algorithms": ["sha256"]}}`, sha1Location, http.StatusUnauthorized},
	} {
		t.Run(tt.name, func(t *testing.T) {
			res := serve(t, tt.content, tt.location, nil)
			assert.Equal(t, tt.status, res.Code, res.Body.String())
		})
	}

	cfg, err := config.LoadFromContent(`{"port": 3001, "options": {"signature_algorithms": ["md5"]}}`)
	require.NoError(t, err)
	_, err = server.New(context.Background(), cfg)
	assert.ErrorContains(t, err, "signature_algorithms")
}

func TestFallbackImageURL(t *testing.T) {
	ts := tests.NewImageServer()
	defer ts.Close()

	content := fmt.Sprintf(`{"port": 3001, "options": {"fallback_image": {"url": "%s/avatar.png"}}}`, ts.URL)
	location := fmt.Sprintf("http://example.com/display?url=%s/missing.jpg&op=resize&w=40", ts.URL)
	res := serve(t, content, location, nil)
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	assert.Equal(t, "no-cache", res.Header().Get("Cache-Control"))
	cfg, format, err := stdimage.DecodeConfig(bytes.NewReader(res.Body.Bytes()))
	require.NoError(t, err)
	assert.Equal(t, "png", format)
	assert.Equal(t, 40, cfg.Width)

	for name, fallback := range map[string]string{
		"missing image": fmt.Sprintf(`{"url": "%s/missing.png"}`, ts.URL),
		"invalid url":   `{"url": "ftp://example.com/a.png"}`,
	} {
		t.Run(name, func(t *testing.T) {
			cfg, err := config.LoadFromContent(`{"port": 3001, "options": {"fallback_image": ` + fallback + `}}`)
			require.NoError(t, err)
			_, err = picfit.NewProcessor(context.Background(), cfg)
			assert.ErrorContains(t, err, "fallback_image")
		})
	}
}

func TestInfo(t *testing.T) {
	ts := tests.NewImageServer()
	defer ts.Close()
	content := `{"port": 3001, "options": {"enable_info": true}}`

	for _, tt := range []struct {
		fixture string
		want    picfit.SourceInfo
	}{
		{"schwarzy.jpg", picfit.SourceInfo{Width: 500, Height: 357, Format: "jpeg", MimeType: "image/jpeg", Frames: 1}},
		{"giphy.webp", picfit.SourceInfo{Width: 100, Height: 75, Format: "webp", MimeType: "image/webp", Frames: 37}},
	} {
		t.Run(tt.fixture, func(t *testing.T) {
			res := serve(t, content, fmt.Sprintf("http://example.com/info?url=%s/%s", ts.URL, tt.fixture), nil)
			require.Equal(t, http.StatusOK, res.Code, res.Body.String())
			var info picfit.SourceInfo
			require.NoError(t, json.Unmarshal(res.Body.Bytes(), &info))
			assert.Positive(t, info.Size)
			info.Size = 0
			assert.Equal(t, tt.want, info)
		})
	}

	res := serve(t, content, fmt.Sprintf("http://example.com/info?url=%s/corrupt.jpg", ts.URL), nil)
	assert.Equal(t, http.StatusUnprocessableEntity, res.Code)

	res = serve(t, `{"port": 3001}`, fmt.Sprintf("http://example.com/info?url=%s/schwarzy.jpg", ts.URL), nil)
	assert.Equal(t, http.StatusNotFound, res.Code, "disabled by default")
}

func TestStageMetrics(t *testing.T) {
	ts := tests.NewImageServer()
	defer ts.Close()
	content := `{"port": 3001, "options": {"enable_prometheus": true}}`

	res := serve(t, content, fmt.Sprintf("http://example.com/display?url=%s/schwarzy.jpg&op=resize&w=50", ts.URL), nil)
	require.Equal(t, http.StatusOK, res.Code)

	res = serve(t, content, "http://example.com/metrics", nil)
	require.Equal(t, http.StatusOK, res.Code)
	for _, stage := range []string{"fetch", "check", "transform"} {
		assert.Contains(t, res.Body.String(), fmt.Sprintf(`picfit_stage_seconds_count{stage=%q}`, stage))
	}
	assert.Contains(t, res.Body.String(), "picfit_coalesced_requests_total")
}

func TestSingleSourceRequest(t *testing.T) {
	var requests atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "image/jpeg")
		http.ServeFile(w, r, "tests/fixtures"+r.URL.Path)
	}))
	defer ts.Close()

	res := serve(t, `{"port": 3001}`, fmt.Sprintf("http://example.com/display?url=%s/schwarzy.jpg&op=resize&w=50", ts.URL), nil)
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	assert.Equal(t, int32(1), requests.Load(), "the source is requested once, its headers come with its content")
}

func TestBase64SourceURL(t *testing.T) {
	ts := tests.NewImageServer()
	defer ts.Close()

	source := ts.URL + "/schwarzy.jpg?size=large&x=1"
	encoded := base64.RawURLEncoding.EncodeToString([]byte(ts.URL + "/schwarzy.jpg"))
	for _, tt := range []struct {
		name   string
		query  string
		status int
	}{
		{"unpadded", "url_b64=" + encoded, http.StatusOK},
		{"padded", "url_b64=" + base64.URLEncoding.EncodeToString([]byte(ts.URL+"/schwarzy.jpg")), http.StatusOK},
		{"query string in the source", "url_b64=" + base64.RawURLEncoding.EncodeToString([]byte(source)), http.StatusOK},
		{"invalid", "url_b64=%25%25%25", http.StatusBadRequest},
	} {
		t.Run(tt.name, func(t *testing.T) {
			res := serve(t, `{"port": 3001}`, "http://example.com/display?op=resize&w=50&"+tt.query, nil)
			assert.Equal(t, tt.status, res.Code, res.Body.String())
		})
	}

	t.Run("info", func(t *testing.T) {
		res := serve(t, `{"port": 3001, "options": {"enable_info": true}}`, "http://example.com/info?url_b64="+encoded, nil)
		require.Equal(t, http.StatusOK, res.Code, res.Body.String())
		assert.Contains(t, res.Body.String(), `"width":500`)
	})

	t.Run("only presets", func(t *testing.T) {
		content := `{"port": 3001, "options": {"only_presets": true, "presets": {"thumb": "op=thumbnail&w=60&h=40"}}}`
		res := serve(t, content, "http://example.com/display?preset=thumb&url_b64="+encoded, nil)
		assert.Equal(t, http.StatusOK, res.Code, res.Body.String())
	})
}

func TestContentDisposition(t *testing.T) {
	ts := tests.NewImageServer()
	defer ts.Close()
	base := fmt.Sprintf("http://example.com/display?url=%s/schwarzy.jpg&op=resize&w=50&fmt=webp", ts.URL)

	for _, tt := range []struct {
		name  string
		query string
		want  string
	}{
		{"none", "", ""},
		{"filename", "&filename=photo", `inline; filename=photo.webp`},
		{"attachment", "&attachment=1", `attachment; filename=image.webp`},
		{"both", "&filename=photo&attachment=true", `attachment; filename=photo.webp`},
		{"sanitized", "&filename=" + url.QueryEscape(`../a"b/c`), `inline; filename=abc.webp`},
		{"non ascii", "&filename=" + url.QueryEscape("été"), `inline; filename*=utf-8''%C3%A9t%C3%A9.webp`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			res := serve(t, `{"port": 3001}`, base+tt.query, nil)
			require.Equal(t, http.StatusOK, res.Code, res.Body.String())
			assert.Equal(t, tt.want, res.Header().Get("Content-Disposition"))
		})
	}

	res := serve(t, `{"port": 3001}`, base+"&attachment=maybe", nil)
	assert.Equal(t, http.StatusBadRequest, res.Code)

	// the file name does not change the image: same cache key
	key := func(query string) string {
		res := serve(t, `{"port": 3001}`, strings.Replace(base, "/display?", "/get?", 1)+query, nil)
		require.Equal(t, http.StatusOK, res.Code, res.Body.String())
		var body map[string]string
		require.NoError(t, json.Unmarshal(res.Body.Bytes(), &body))
		return body["key"]
	}
	assert.Equal(t, key(""), key("&filename=photo&attachment=1"))
}

func TestMaxBytes(t *testing.T) {
	ts := tests.NewImageServer()
	defer ts.Close()
	content := `{"port": 3001, "engine": {` + vipsBackends + `}}`
	base := fmt.Sprintf("http://example.com/display?url=%s/schwarzy.jpg&op=resize&w=400&q=95", ts.URL)

	full := serve(t, content, base, nil)
	require.Equal(t, http.StatusOK, full.Code)
	size := full.Body.Len()

	for _, format := range []string{"jpg", "webp"} {
		t.Run(format, func(t *testing.T) {
			limit := size / 3
			res := serve(t, content, fmt.Sprintf("%s&fmt=%s&max_bytes=%d", base, format, limit), nil)
			require.Equal(t, http.StatusOK, res.Code, res.Body.String())
			assert.LessOrEqual(t, res.Body.Len(), limit)
			cfg, _, err := stdimage.DecodeConfig(bytes.NewReader(res.Body.Bytes()))
			require.NoError(t, err)
			assert.Equal(t, 400, cfg.Width)
		})
	}

	t.Run("unreachable size returns the smallest", func(t *testing.T) {
		res := serve(t, content, base+"&max_bytes=10", nil)
		require.Equal(t, http.StatusOK, res.Code, res.Body.String())
		assert.Less(t, res.Body.Len(), size/3)
	})

	t.Run("lossless format", func(t *testing.T) {
		res := serve(t, content, base+"&fmt=png&max_bytes=10", nil)
		require.Equal(t, http.StatusOK, res.Code, res.Body.String())
		assert.Equal(t, "image/png", res.Header().Get("Content-Type"))
	})

	for _, value := range []string{"0", "-1", "abc"} {
		res := serve(t, content, base+"&max_bytes="+value, nil)
		assert.Equal(t, http.StatusBadRequest, res.Code, value)
	}
}

func TestICOSource(t *testing.T) {
	ts := tests.NewImageServer()
	defer ts.Close()

	for _, content := range []string{`{"port": 3001}`, `{"port": 3001, "engine": {` + vipsBackends + `}}`} {
		res := serve(t, content, fmt.Sprintf("http://example.com/display?url=%s/favicon.ico&op=resize&w=24", ts.URL), nil)
		require.Equal(t, http.StatusOK, res.Code, res.Body.String())
		assert.Equal(t, "image/png", res.Header().Get("Content-Type"))
		cfg, _, err := stdimage.DecodeConfig(bytes.NewReader(res.Body.Bytes()))
		require.NoError(t, err)
		assert.Equal(t, 24, cfg.Width, "resized from the largest image of the icon, 48x48")
	}

	res := serve(t, `{"port": 3001, "options": {"enable_info": true}}`, fmt.Sprintf("http://example.com/info?url=%s/favicon.ico", ts.URL), nil)
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	var info picfit.SourceInfo
	require.NoError(t, json.Unmarshal(res.Body.Bytes(), &info))
	assert.Equal(t, 48, info.Width)
	assert.Equal(t, "ico", info.Format)
}

func TestFaceGravity(t *testing.T) {
	ts := tests.NewImageServer()
	defer ts.Close()
	enabled := `{"port": 3001, "options": {"enable_prometheus": true, "enable_info": true}, "engine": {"face_detection": {"enabled": true}}}`
	thumbnail := func(fixture, gravity string) string {
		return fmt.Sprintf("http://example.com/display?url=%s/%s&op=thumbnail&w=200&h=200&fmt=png&gravity=%s", ts.URL, fixture, gravity)
	}
	// whiteness returns the share of white pixels of the image of a response
	whiteness := func(t *testing.T, res *httptest.ResponseRecorder) float64 {
		t.Helper()
		require.Equal(t, http.StatusOK, res.Code, res.Body.String())
		img, err := png.Decode(res.Body)
		require.NoError(t, err)
		var white int
		bounds := img.Bounds()
		for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
			for x := bounds.Min.X; x < bounds.Max.X; x++ {
				if r, g, b, _ := img.At(x, y).RGBA(); r > 0xf000 && g > 0xf000 && b > 0xf000 {
					white++
				}
			}
		}
		return float64(white) / float64(bounds.Dx()*bounds.Dy())
	}

	t.Run("disabled", func(t *testing.T) {
		res := serve(t, `{"port": 3001}`, thumbnail("offcenter.jpg", "face"), nil)
		assert.Equal(t, http.StatusBadRequest, res.Code)
		assert.Contains(t, res.Body.String(), "face_detection")
	})

	for name, content := range map[string]string{
		"goimage": enabled,
		"vips":    `{"port": 3001, "engine": {"face_detection": {"enabled": true}, ` + vipsBackends + `}}`,
	} {
		t.Run("the face is kept with "+name, func(t *testing.T) {
			// offcenter.jpg is a portrait (with a white speech bubble) at the right of a white canvas
			assert.Greater(t, whiteness(t, serve(t, content, thumbnail("offcenter.jpg", "center"), nil)), 0.95,
				"a centered crop misses the portrait")
			assert.Less(t, whiteness(t, serve(t, content, thumbnail("offcenter.jpg", "face"), nil)), 0.3,
				"the portrait is kept")
		})

		t.Run("without face with "+name, func(t *testing.T) {
			res := serve(t, content, thumbnail("avatar.png", "face"), nil)
			require.Equal(t, http.StatusOK, res.Code, "the smart gravity with vips, the center otherwise")
		})
	}

	t.Run("the first operation only", func(t *testing.T) {
		location := fmt.Sprintf("http://example.com/display?url=%s/offcenter.jpg&op=thumbnail&w=200&h=200&gravity=face&op=op:resize+w:100", ts.URL)
		res := serve(t, enabled, location, nil)
		require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	})

	t.Run("metrics", func(t *testing.T) {
		tests.Run(t, func(t *testing.T, suite *tests.Suite) {
			srv, err := server.New(context.Background(), suite.Config)
			require.NoError(t, err)
			for _, location := range []string{thumbnail("offcenter.jpg", "face"), thumbnail("avatar.png", "face")} {
				res := httptest.NewRecorder()
				srv.ServeHTTP(res, httptest.NewRequest("GET", location, nil))
				require.Equal(t, http.StatusOK, res.Code)
			}

			res := httptest.NewRecorder()
			srv.ServeHTTP(res, httptest.NewRequest("GET", "http://example.com/metrics", nil))
			assert.Contains(t, res.Body.String(), `picfit_stage_seconds_count{stage="detect"}`)
			assert.Contains(t, res.Body.String(), `picfit_face_detections_total{result="found"}`)
			assert.Contains(t, res.Body.String(), `picfit_face_detections_total{result="none"}`)
		}, tests.WithConfig(enabled))
	})

	t.Run("info", func(t *testing.T) {
		res := serve(t, enabled, fmt.Sprintf("http://example.com/info?url=%s/offcenter.jpg", ts.URL), nil)
		require.Equal(t, http.StatusOK, res.Code, res.Body.String())
		var info picfit.SourceInfo
		require.NoError(t, json.Unmarshal(res.Body.Bytes(), &info))
		require.Len(t, info.Faces, 1)
		assert.InDelta(t, 0.83, info.Faces[0].X, 0.03)

		res = serve(t, enabled, fmt.Sprintf("http://example.com/info?url=%s/avatar.png", ts.URL), nil)
		require.Equal(t, http.StatusOK, res.Code, res.Body.String())
		assert.Contains(t, res.Body.String(), `"faces":[]`, "no face, the detection ran")

		res = serve(t, `{"port": 3001, "options": {"enable_info": true}}`, fmt.Sprintf("http://example.com/info?url=%s/offcenter.jpg", ts.URL), nil)
		assert.NotContains(t, res.Body.String(), "faces", "without detection")
	})
}
