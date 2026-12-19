package backend

import (
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTrimMemory(t *testing.T) {
	// glibc has malloc_trim, the C libraries of macOS and musl do not
	if runtime.GOOS == "linux" {
		assert.True(t, TrimMemory())
	} else {
		TrimMemory()
	}
	// no ticker without interval, the call returns at once
	StartMemoryTrimmer(0)
}
