package store

import (
	"errors"
	"io/fs"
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
