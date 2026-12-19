package backend

/*
#define _GNU_SOURCE
#include <dlfcn.h>
#include <stddef.h>

typedef int (*picfit_malloc_trim_fn)(size_t);

static picfit_malloc_trim_fn picfit_malloc_trim_lookup(void) {
	return (picfit_malloc_trim_fn)dlsym(RTLD_DEFAULT, "malloc_trim");
}

static int picfit_malloc_trim(picfit_malloc_trim_fn fn) {
	return fn(0);
}
*/
import "C"

import (
	"sync"
	"time"
)

// mallocTrim is malloc_trim of glibc, nil with a C library which has none (musl, macOS).
var mallocTrim = sync.OnceValue(func() C.picfit_malloc_trim_fn {
	return C.picfit_malloc_trim_lookup()
})

// TrimMemory returns the free memory of the C allocator, used by libvips, to the system.
// glibc keeps the memory freed by the libvips threads for later allocations: the
// resident memory of the process stays at its peak. It reports whether the C library can.
func TrimMemory() bool {
	fn := mallocTrim()
	if fn == nil {
		return false
	}
	C.picfit_malloc_trim(fn)
	return true
}

var trimmerStarted sync.Once

// StartMemoryTrimmer calls TrimMemory every interval, once per process.
func StartMemoryTrimmer(interval time.Duration) {
	if interval <= 0 || mallocTrim() == nil {
		return
	}
	trimmerStarted.Do(func() {
		go func() {
			ticker := time.NewTicker(interval)
			defer ticker.Stop()
			for range ticker.C {
				TrimMemory()
			}
		}()
	})
}
