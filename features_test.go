package picfit_test

import (
	"bytes"
	"context"
	"fmt"
	stdimage "image"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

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
		assert.Equal(t, http.StatusInternalServerError, res.Code, "no backend reads svg")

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
		"unknown format": `{"port": 3001, "options": {"fallback_image": {"path": "README.rst"}}}`,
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
