package picfit_test

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/thoas/picfit"
	"github.com/thoas/picfit/config"
	"github.com/thoas/picfit/server"
)

// runServer runs a picfit server on a free port, shutdown stops it and returns the error of Run.
func runServer(t *testing.T, options string, sections ...string) (addr string, shutdown func() error) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	port := listener.Addr().(*net.TCPAddr).Port
	require.NoError(t, listener.Close())

	sections = append(sections, fmt.Sprintf(`"port": %d`, port), fmt.Sprintf(`"options": {%s}`, options))
	cfg, err := config.LoadFromContent("{" + strings.Join(sections, ",") + "}")
	require.NoError(t, err)
	srv, err := server.New(context.Background(), cfg)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	stopped := make(chan error, 1)
	go func() { stopped <- srv.Run(ctx) }()

	addr = fmt.Sprintf("127.0.0.1:%d", port)
	require.Eventually(t, func() bool {
		conn, err := net.Dial("tcp", addr)
		if err != nil {
			return false
		}
		conn.Close()
		return true
	}, 5*time.Second, 10*time.Millisecond)

	return addr, func() error {
		cancel()
		select {
		case err := <-stopped:
			return err
		case <-time.After(15 * time.Second):
			return fmt.Errorf("the server did not stop")
		}
	}
}

// slowS3 is a destination storage which takes delay to store a file.
func slowS3(t *testing.T, delay time.Duration) (section string, started, stored *atomic.Int32) {
	t.Helper()
	started, stored = new(atomic.Int32), new(atomic.Int32)
	done := make(chan struct{})
	s3 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		started.Add(1)
		select {
		case <-time.After(delay):
			stored.Add(1)
		case <-done:
		}
	}))
	t.Cleanup(func() {
		close(done)
		s3.Close()
	})

	return fmt.Sprintf(`"storage": {
		"src": {"type": "fs", "location": "tests/fixtures"},
		"dst": {"type": "s3", "endpoint": %q, "region": "us-east-1", "bucket_name": "bucket",
			"access_key_id": "key", "secret_access_key": "secret"}
	}`, s3.URL), started, stored
}

func displayAvatar(t *testing.T, addr string) {
	t.Helper()
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}
	res, err := client.Get("http://" + addr + "/display?path=avatar.png&op=resize&w=10")
	require.NoError(t, err)
	defer res.Body.Close()
	_, err = io.Copy(io.Discard, res.Body)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, res.StatusCode)
}

func TestShutdownWaitsForTheImagesBeingStored(t *testing.T) {
	storage, started, stored := slowS3(t, 500*time.Millisecond)
	addr, shutdown := runServer(t, "", storage)

	displayAvatar(t, addr)
	require.Eventually(t, func() bool { return started.Load() == 1 }, 5*time.Second, time.Millisecond)
	require.Zero(t, stored.Load(), "the response does not wait for the storage")

	assert.NoError(t, shutdown())
	assert.Equal(t, int32(1), stored.Load())
}

func TestShutdownTimeout(t *testing.T) {
	storage, started, stored := slowS3(t, 10*time.Second)
	addr, shutdown := runServer(t, `"shutdown_timeout": 1`, storage)

	displayAvatar(t, addr)
	require.Eventually(t, func() bool { return started.Load() == 1 }, 5*time.Second, time.Millisecond)

	begin := time.Now()
	assert.ErrorIs(t, shutdown(), context.DeadlineExceeded)
	assert.Less(t, time.Since(begin), 5*time.Second)
	assert.Zero(t, stored.Load())
}

func TestSlowClientsAreDisconnected(t *testing.T) {
	for _, tt := range []struct {
		name, options, request string
	}{
		{"headers", `"read_header_timeout": 1`, "GET /healthcheck HTTP/1.1\r\nHost: a\r\n"},
		{"body", `"read_timeout": 1, "enable_upload": true`,
			"POST /upload HTTP/1.1\r\nHost: a\r\nContent-Type: multipart/form-data; boundary=b\r\nContent-Length: 1000\r\n\r\n--b\r\n"},
		{"idle", `"idle_timeout": 1`, "GET /healthcheck HTTP/1.1\r\nHost: a\r\n\r\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			addr, shutdown := runServer(t, tt.options)
			conn, err := net.Dial("tcp", addr)
			require.NoError(t, err)
			defer conn.Close()
			_, err = io.WriteString(conn, tt.request)
			require.NoError(t, err)

			// the server answers or not, then closes the connection
			require.NoError(t, conn.SetReadDeadline(time.Now().Add(5*time.Second)))
			_, err = io.Copy(io.Discard, conn)
			assert.NoError(t, err, "the connection is still open")
			assert.NoError(t, shutdown())
		})
	}
}

// the timeout to read a request does not limit its processing
func TestReadTimeoutDoesNotStopTheProcessing(t *testing.T) {
	img, err := os.ReadFile("tests/fixtures/avatar.png")
	require.NoError(t, err)
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(1500 * time.Millisecond)
		w.Header().Set("Content-Type", "image/png")
		w.Write(img)
	}))
	defer source.Close()

	addr, shutdown := runServer(t, `"read_header_timeout": 1, "read_timeout": 1`)
	conn, err := net.Dial("tcp", addr)
	require.NoError(t, err)
	defer conn.Close()
	fmt.Fprintf(conn, "GET /display?url=%s/avatar.png&op=resize&w=10 HTTP/1.1\r\nHost: a\r\nConnection: close\r\n\r\n", source.URL)
	res, err := http.ReadResponse(bufio.NewReader(conn), nil)
	require.NoError(t, err)
	defer res.Body.Close()
	assert.Equal(t, http.StatusOK, res.StatusCode)
	assert.NoError(t, shutdown())
}

func TestNegativeTimeoutIsRefused(t *testing.T) {
	cfg, err := config.LoadFromContent(`{"options": {"read_timeout": -1}}`)
	require.NoError(t, err)
	_, err = server.New(context.Background(), cfg)
	assert.ErrorContains(t, err, "options.read_timeout: -1 is negative")
}

func TestIfNoneMatch(t *testing.T) {
	cfg, err := config.LoadFromContent(fmt.Sprintf(`{
		"kvstore": {"type": "cache"},
		"options": {"cache_control": "public, max-age=60"},
		"storage": {"src": {"type": "fs", "location": "tests/fixtures"}, "dst": {"type": "fs", "location": %q}}
	}`, t.TempDir()))
	require.NoError(t, err)
	processor, err := picfit.NewProcessor(context.Background(), cfg)
	require.NoError(t, err)
	srv, err := server.NewHTTPServer(cfg, processor)
	require.NoError(t, err)

	get := func(path, query string, headers map[string]string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path+"?path=avatar.png&op=resize&w=10"+query, nil)
		for name, value := range headers {
			req.Header.Set(name, value)
		}
		res := httptest.NewRecorder()
		srv.ServeHTTP(res, req)
		// the image is stored after the response: the next request would read a file being written
		require.NoError(t, processor.Wait(context.Background()))
		return res
	}

	// not stored yet: the image is generated whatever the header
	res := get("/display", "", map[string]string{"If-None-Match": "*"})
	require.Equal(t, http.StatusOK, res.Code)
	etag := res.Header().Get("ETag")
	require.NotEmpty(t, etag)

	const since = "Mon, 02 Jan 2006 15:04:05 GMT"
	for _, tt := range []struct {
		name    string
		query   string
		headers map[string]string
		status  int
	}{
		{"same", "", map[string]string{"If-None-Match": etag}, 304},
		{"quoted", "", map[string]string{"If-None-Match": `"` + etag + `"`}, 304},
		{"weak in a list", "", map[string]string{"If-None-Match": `"other", W/"` + etag + `"`}, 304},
		{"any", "", map[string]string{"If-None-Match": "*"}, 304},
		{"other", "", map[string]string{"If-None-Match": `"other"`}, 200},
		{"forced", "&force=1", map[string]string{"If-None-Match": etag}, 200},
		{"modified since", "", map[string]string{"If-Modified-Since": since}, 304},
		{"none match first", "", map[string]string{"If-None-Match": `"other"`, "If-Modified-Since": since}, 200},
	} {
		t.Run(tt.name, func(t *testing.T) {
			res := get("/display", tt.query, tt.headers)
			require.Equal(t, tt.status, res.Code)
			assert.Equal(t, etag, res.Header().Get("ETag"))
			assert.Equal(t, "public, max-age=60", res.Header().Get("Cache-Control"))
			if tt.status == http.StatusNotModified {
				assert.Empty(t, res.Body.Bytes())
			} else {
				assert.NotEmpty(t, res.Body.Bytes())
			}
		})
	}

	// the other methods have no ETag
	assert.Equal(t, http.StatusOK, get("/get", "", map[string]string{"If-None-Match": etag}).Code)
}

func TestSourceETagIsNotSent(t *testing.T) {
	img, err := os.ReadFile("tests/fixtures/avatar.png")
	require.NoError(t, err)
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("ETag", `"source"`)
		w.Write(img)
	}))
	defer source.Close()

	// one of the two ETags was sent, at random
	for range 20 {
		res := serve(t, `{}`, "http://example.com/display?op=resize&w=10&url="+source.URL+"/avatar.png", nil)
		require.Equal(t, http.StatusOK, res.Code)
		require.NotEqual(t, `"source"`, res.Header().Get("ETag"))
	}
}
