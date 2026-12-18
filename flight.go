package picfit

import (
	"bytes"
	"context"
	"fmt"
	"maps"
	"runtime/debug"
	"sync"

	"github.com/thoas/picfit/image"
)

// processed is the result of a processing, shared by the identical requests.
type processed struct {
	file *image.ImageFile
	data []byte
}

// imageFile returns a copy of the processed file with its own response stream.
func (r *processed) imageFile() *image.ImageFile {
	return &image.ImageFile{
		Filepath:   r.file.Filepath,
		Headers:    maps.Clone(r.file.Headers),
		HTTPStream: bytes.NewReader(r.data),
		Key:        r.file.Key,
		Status:     r.file.Status,
		Storage:    r.file.Storage,
	}
}

// flightGroup runs a single processing for the identical requests received at the same time.
type flightGroup struct {
	mu    sync.Mutex
	calls map[string]*flightCall
}

type flightCall struct {
	done    chan struct{}
	result  *processed
	err     error
	waiters int
	cancel  context.CancelFunc
}

// do runs fn once for the concurrent calls with the same key and returns its result to each of them,
// with shared true for the calls that joined a running processing.
// fn runs with a context detached from the callers: it stops only when no caller waits for it anymore.
func (g *flightGroup) do(ctx context.Context, key string, fn func(context.Context) (*processed, error)) (*processed, bool, error) {
	g.mu.Lock()
	if g.calls == nil {
		g.calls = map[string]*flightCall{}
	}
	call, shared := g.calls[key]
	if !shared {
		workctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
		call = &flightCall{done: make(chan struct{}), cancel: cancel}
		g.calls[key] = call
		go g.run(workctx, key, call, fn)
	}
	call.waiters++
	g.mu.Unlock()

	select {
	case <-call.done:
		return call.result, shared, call.err
	case <-ctx.Done():
		g.mu.Lock()
		call.waiters--
		if call.waiters == 0 {
			// nobody waits for the result: stop the processing, the next request starts a new one
			call.cancel()
			g.forget(key, call)
		}
		g.mu.Unlock()
		return nil, shared, ctx.Err()
	}
}

func (g *flightGroup) run(ctx context.Context, key string, call *flightCall, fn func(context.Context) (*processed, error)) {
	defer func() {
		// the processing runs outside of the request goroutine, where the recover middleware cannot catch a panic
		if r := recover(); r != nil {
			call.err = fmt.Errorf("panic during the processing: %v\n%s", r, debug.Stack())
		}
		call.cancel()
		g.mu.Lock()
		g.forget(key, call)
		g.mu.Unlock()
		close(call.done)
	}()
	call.result, call.err = fn(ctx)
}

// forget removes call from the group, unless a new call replaced it. g.mu must be held.
func (g *flightGroup) forget(key string, call *flightCall) {
	if g.calls[key] == call {
		delete(g.calls, key)
	}
}
