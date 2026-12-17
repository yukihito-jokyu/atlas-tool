package gosource

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVersionOfTheRunningProgramIsKnown(t *testing.T) {
	t.Parallel()

	if v := Version(); v == "" || v != Version() {
		t.Errorf("Version() = %q, then %q, want the same known value", v, Version())
	}
}

func TestVersionChangesOnlyWithTheProgram(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}

		return path
	}
	built := write("atlas", "program 1")
	same := write("atlas-copy", "program 1")
	changed := write("atlas-new", "program 2")

	if versionOf(built) != versionOf(same) {
		t.Error("the same program has different versions")
	}

	if versionOf(built) == versionOf(changed) {
		t.Error("a changed program has the same version")
	}

	if v := versionOf(filepath.Join(dir, "missing")); v != "" {
		t.Errorf("version of a missing program = %q, want empty", v)
	}
}
