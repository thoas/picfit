package storage

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	fsstorage "github.com/ulule/gostorages/fs"
)

func newFSStorage(location string) *Storage {
	return &Storage{storage: fsstorage.NewStorage(fsstorage.Config{Root: location}), cfg: StorageConfig{Location: location}}
}

// readerFunc is a reader which observes the storage while a file is written.
type readerFunc func(p []byte) (int, error)

func (f readerFunc) Read(p []byte) (int, error) { return f(p) }

func TestSaveKeepsThePreviousFileUntilTheEnd(t *testing.T) {
	location := t.TempDir()
	s := newFSStorage(location)
	ctx := context.Background()
	if err := s.Save(ctx, bytes.NewBufferString("previous"), "a/b.png"); err != nil {
		t.Fatal(err)
	}

	check := func(want string) {
		t.Helper()
		got, err := os.ReadFile(filepath.Join(location, "a", "b.png"))
		if err != nil || string(got) != want {
			t.Fatalf("got %q, %v, want %q", got, err, want)
		}
		if entries, _ := os.ReadDir(filepath.Join(location, "a")); want != "" && len(entries) > 2 {
			t.Fatalf("unexpected files: %v", entries)
		}
	}

	// a failed write leaves the previous file, and nothing else
	failure := errors.New("failure")
	err := s.Save(ctx, readerFunc(func([]byte) (int, error) {
		check("previous")
		return 0, failure
	}), "a/b.png")
	if !errors.Is(err, failure) {
		t.Fatalf("Save: %v", err)
	}
	check("previous")

	content := bytes.NewBufferString("next")
	err = s.Save(ctx, readerFunc(func(p []byte) (int, error) {
		check("previous")
		return content.Read(p)
	}), "a/b.png")
	if err != nil {
		t.Fatal(err)
	}
	check("next")

	entries, err := os.ReadDir(filepath.Join(location, "a"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("temporary files are left: %v %v", entries, err)
	}
}

func TestSaveIsReadableByOthers(t *testing.T) {
	location := t.TempDir()
	if err := newFSStorage(location).Save(context.Background(), io.LimitReader(bytes.NewBufferString("x"), 1), "a.png"); err != nil {
		t.Fatal(err)
	}
	// same mode as a file created by the process, given its umask
	reference := filepath.Join(location, "reference")
	file, err := os.Create(reference)
	if err != nil {
		t.Fatal(err)
	}
	file.Close()
	want, _ := os.Stat(reference)
	got, err := os.Stat(filepath.Join(location, "a.png"))
	if err != nil || got.Mode() != want.Mode() {
		t.Fatalf("mode %v, %v, want %v", got.Mode(), err, want.Mode())
	}
}
