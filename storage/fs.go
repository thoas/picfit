package storage

import (
	"io"
	"os"
	"path/filepath"

	"github.com/google/uuid"
	"github.com/pkg/errors"
)

// saveFile writes content to path in the root directory. The file is written next to path, then
// renamed: the requests reading path meanwhile get the previous file, neither an empty nor a partial one.
func saveFile(root, path string, content io.Reader) error {
	path = filepath.Join(root, path)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return errors.WithStack(err)
	}

	// not os.CreateTemp: its files are only readable by their owner
	temporary := filepath.Join(filepath.Dir(path), ".picfit-"+uuid.NewString())
	file, err := os.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
	if err != nil {
		return errors.WithStack(err)
	}
	_, err = io.Copy(file, content)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(temporary, path)
	}
	if err != nil {
		os.Remove(temporary)
		return errors.WithStack(err)
	}
	return nil
}
