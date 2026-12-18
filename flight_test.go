package picfit

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/thoas/picfit/image"
)

func TestFlightGroupSharesProcessing(t *testing.T) {
	var (
		group   flightGroup
		calls   atomic.Int32
		release = make(chan struct{})
		wg      sync.WaitGroup
		shares  atomic.Int32
	)
	fn := func(ctx context.Context) (*processed, error) {
		calls.Add(1)
		<-release
		return &processed{file: &image.ImageFile{Headers: map[string]string{"ETag": "k"}}, data: []byte("data")}, nil
	}

	for range 10 {
		wg.Go(func() {
			result, shared, err := group.do(context.Background(), "k", fn)
			assert.NoError(t, err)
			assert.Equal(t, "data", string(result.data))
			if shared {
				shares.Add(1)
			}
		})
	}
	// let every caller join the processing before it ends
	require.Eventually(t, func() bool {
		group.mu.Lock()
		defer group.mu.Unlock()
		return group.calls["k"] != nil && group.calls["k"].waiters == 10
	}, time.Second, time.Millisecond)
	close(release)
	wg.Wait()

	assert.Equal(t, int32(1), calls.Load())
	assert.Equal(t, int32(9), shares.Load())

	// the next call starts a new processing
	_, shared, err := group.do(context.Background(), "k", fn)
	require.NoError(t, err)
	assert.False(t, shared)
	assert.Equal(t, int32(2), calls.Load())
}

func TestFlightGroupCancellation(t *testing.T) {
	var group flightGroup
	started := make(chan struct{})
	stopped := make(chan error, 1)
	fn := func(ctx context.Context) (*processed, error) {
		close(started)
		<-ctx.Done()
		stopped <- ctx.Err()
		return nil, ctx.Err()
	}

	first, cancelFirst := context.WithCancel(context.Background())
	second, cancelSecond := context.WithCancel(context.Background())
	errs := make(chan error, 2)
	go func() { _, _, err := group.do(first, "k", fn); errs <- err }()
	<-started
	go func() { _, _, err := group.do(second, "k", fn); errs <- err }()
	require.Eventually(t, func() bool {
		group.mu.Lock()
		defer group.mu.Unlock()
		return group.calls["k"].waiters == 2
	}, time.Second, time.Millisecond)

	// a caller leaves: the processing goes on for the other one
	cancelFirst()
	assert.ErrorIs(t, <-errs, context.Canceled)
	select {
	case <-stopped:
		t.Fatal("the processing stopped while a caller waits for it")
	case <-time.After(20 * time.Millisecond):
	}

	// the last caller leaves: the processing stops
	cancelSecond()
	assert.ErrorIs(t, <-errs, context.Canceled)
	select {
	case err := <-stopped:
		assert.ErrorIs(t, err, context.Canceled)
	case <-time.After(time.Second):
		t.Fatal("the processing did not stop")
	}
}

func TestFlightGroupPanic(t *testing.T) {
	var group flightGroup
	_, _, err := group.do(context.Background(), "k", func(context.Context) (*processed, error) {
		panic("boom")
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "boom")
	assert.False(t, errors.Is(err, context.Canceled))
}
