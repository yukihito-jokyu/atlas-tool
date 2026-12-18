package store

import (
	"errors"
	"io/fs"
	"os"
	"testing"
)

func TestSavedInstanceOpensFromANewStore(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	want := Instance{Address: "127.0.0.1:28527", Token: "token"}

	if err := New(dir).SaveInstance(want); err != nil {
		t.Fatal(err)
	}

	got, err := New(dir).Instance()
	if err != nil || got != want {
		t.Errorf("Instance() = %+v, %v, want %+v", got, err, want)
	}
}

func TestInstanceNotSaved(t *testing.T) {
	t.Parallel()

	if got, err := New(t.TempDir()).Instance(); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Instance() = %+v, %v, want fs.ErrNotExist", got, err)
	}
}

func TestInstanceOfCopiedFolderIsNotRead(t *testing.T) {
	t.Parallel()

	original, copied := t.TempDir(), t.TempDir()
	if err := New(original).SaveInstance(Instance{Address: "127.0.0.1:28527", Token: "token"}); err != nil {
		t.Fatal(err)
	}

	if err := os.CopyFS(copied, os.DirFS(original)); err != nil {
		t.Fatal(err)
	}

	if got, err := New(copied).Instance(); err == nil {
		t.Errorf("Instance() = %+v, want an error for the record of another folder", got)
	}
}
