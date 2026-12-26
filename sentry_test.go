package picfit_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/getsentry/sentry-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The events sent to Sentry carry the tags of sentry.tags.
func TestSentryTags(t *testing.T) {
	bodies := make(chan string, 10)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err == nil {
			bodies <- string(body)
		}
		_, _ = w.Write([]byte("{}"))
	}))
	defer ts.Close()
	// the client of sentry is global: the next tests do not report to ts
	defer func() { require.NoError(t, sentry.Init(sentry.ClientOptions{})) }()

	content := `{"port": 3001, "sentry": {
		"dsn": "http://key@` + ts.Listener.Addr().String() + `/1",
		"tags": {"env": "production"}
	}}`
	res := serve(t, content, "http://example.com/panic", nil)
	require.Equal(t, http.StatusInternalServerError, res.Code)
	require.True(t, sentry.Flush(5*time.Second))

	select {
	case body := <-bodies:
		assert.Contains(t, body, `"tags":{"env":"production"}`)
	case <-time.After(5 * time.Second):
		t.Fatal("no event was sent to Sentry")
	}
}
