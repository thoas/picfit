package middleware

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPresetsApply(t *testing.T) {
	presets, err := ParsePresets(map[string]string{
		"thumb":   "op=thumbnail&w=100&h=100",
		"flipped": "op=resize&op=flip&pos=h",
	})
	require.NoError(t, err)

	params := map[string]any{"url": "http://example.com/a.png", "w": "50", "preset": "thumb"}
	require.NoError(t, presets.Apply(params, "thumb"))
	assert.Equal(t, map[string]any{"url": "http://example.com/a.png", "w": "50", "h": "100", "op": "thumbnail"}, params)

	params = map[string]any{"preset": "flipped"}
	require.NoError(t, presets.Apply(params, "flipped"))
	assert.Equal(t, []string{"resize", "flip"}, params["op"])

	assert.Error(t, presets.Apply(map[string]any{}, "thumb,unknown"))

	for _, raw := range []map[string]string{
		{"empty": ""},
		{"source": "path=a.png"},
		{"signed": "sig=abc"},
		{"nested": "preset=thumb"},
		{"invalid": "w=%zz"},
	} {
		_, err := ParsePresets(raw)
		assert.Error(t, err, raw)
	}
}

func TestApplyClientHints(t *testing.T) {
	for _, tt := range []struct {
		name    string
		params  map[string]any
		headers map[string]string
		want    map[string]any
		changed bool
	}{
		{"dpr", map[string]any{"w": "10"}, map[string]string{"Sec-CH-DPR": "2.625"}, map[string]any{"w": "10", "dpr": "2.63"}, true},
		{"dpr 1 is ignored", map[string]any{"w": "10"}, map[string]string{"DPR": "1"}, map[string]any{"w": "10"}, false},
		{"dpr is capped", map[string]any{"w": "10"}, map[string]string{"DPR": "9"}, map[string]any{"w": "10", "dpr": "5"}, true},
		{"width", map[string]any{}, map[string]string{"Width": "320", "DPR": "2"}, map[string]any{"w": "320"}, true},
		{"width with height", map[string]any{"h": "10"}, map[string]string{"Width": "320"}, map[string]any{"h": "10"}, false},
		{"negative width", map[string]any{}, map[string]string{"Width": "-1"}, map[string]any{}, false},
		{"no hint", map[string]any{"w": "10"}, nil, map[string]any{"w": "10"}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			header := http.Header{}
			for k, v := range tt.headers {
				header.Set(k, v)
			}
			assert.Equal(t, tt.changed, ApplyClientHints(tt.params, header))
			assert.Equal(t, tt.want, tt.params)
		})
	}
}
