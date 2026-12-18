package middleware

import "testing"

func TestNegotiateFormat(t *testing.T) {
	formats := []string{"avif", "webp"}
	for _, tt := range []struct {
		accept string
		want   string
	}{
		{"", ""},
		{"*/*", ""},
		{"image/*", ""},
		{"image/webp,*/*", "webp"},
		{"image/avif,image/webp,image/apng,image/*,*/*;q=0.8", "avif"},
		{"image/avif;q=0, image/webp", "webp"},
		{"IMAGE/WEBP ; q=0.5", "webp"},
		{"image/png", ""},
	} {
		if got := NegotiateFormat(tt.accept, formats); got != tt.want {
			t.Errorf("NegotiateFormat(%q) = %q, want %q", tt.accept, got, tt.want)
		}
	}

	if got := NegotiateFormat("image/avif,image/webp", []string{"webp", "avif"}); got != "webp" {
		t.Errorf("the configured order must win, got %q", got)
	}
}
