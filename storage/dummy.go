package storage

import (
	"context"
	"io"

	"github.com/ulule/gostorages"
)

// DummyStorage is the storage of a picfit without storage configured: it keeps no file,
// what is saved is discarded and every file does not exist.
type DummyStorage struct {
}

func (s *DummyStorage) Save(ctx context.Context, content io.Reader, filepath string) error {
	_, err := io.Copy(io.Discard, content)
	return err
}

func (s *DummyStorage) Delete(ctx context.Context, filepath string) error {
	return nil
}

// Open returns gostorages.ErrNotExist: a nil stream made the processing panic.
func (s *DummyStorage) Open(ctx context.Context, filepath string) (io.ReadCloser, error) {
	return nil, gostorages.ErrNotExist
}

func (s DummyStorage) Stat(ctx context.Context, path string) (*gostorages.Stat, error) {
	return nil, gostorages.ErrNotExist
}

func (s DummyStorage) OpenWithStat(ctx context.Context, path string) (io.ReadCloser, *gostorages.Stat, error) {
	return nil, nil, gostorages.ErrNotExist
}
