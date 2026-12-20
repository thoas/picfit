package storage

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/ulule/gostorages"
	fsstorage "github.com/ulule/gostorages/fs"
)

func TestPathOutsideTheRootIsRefused(t *testing.T) {
	root := t.TempDir()
	location := filepath.Join(root, "storage")
	if err := os.MkdirAll(location, 0o755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(root, "outside.png")
	if err := os.WriteFile(outside, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := &Storage{storage: fsstorage.NewStorage(fsstorage.Config{Root: location}), cfg: StorageConfig{Location: location}}
	ctx := context.Background()

	for _, path := range []string{"../outside.png", "a/../../outside.png", "..", `..\outside.png`, "/../outside.png"} {
		if _, err := s.Stat(ctx, path); !errors.Is(err, ErrInvalidPath) || !errors.Is(err, gostorages.ErrNotExist) {
			t.Errorf("Stat(%q): error = %v", path, err)
		}
		if _, err := s.Open(ctx, path); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("Open(%q): error = %v", path, err)
		}
		if _, _, err := s.OpenWithStat(ctx, path); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("OpenWithStat(%q): error = %v", path, err)
		}
		if err := s.Save(ctx, bytes.NewReader([]byte("y")), path); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("Save(%q): error = %v", path, err)
		}
		if err := s.Delete(ctx, path); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("Delete(%q): error = %v", path, err)
		}
	}
	if content, err := os.ReadFile(outside); err != nil || string(content) != "x" {
		t.Fatalf("the file outside of the storage was changed: %q %v", content, err)
	}

	// names which only contain dots are files of the storage
	if err := s.Save(ctx, bytes.NewReader([]byte("y")), "a..b/..c.png"); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if _, err := s.Stat(ctx, "a..b/..c.png"); err != nil {
		t.Fatalf("Stat: %v", err)
	}
}
