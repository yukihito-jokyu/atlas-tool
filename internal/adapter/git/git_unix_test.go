//go:build unix

package git

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// ANA-24。応答しない git を、要求とは別の上限で止め、git の外とは言わない。止めた git の下のプロセスも残さない。
func TestCheckRepositoryStopsAGitThatDoesNotAnswer(t *testing.T) {
	bin := t.TempDir()
	started := filepath.Join(t.TempDir(), "started")
	writeFile(t, filepath.Join(bin, "git"), "#!/bin/sh\necho $$ > '"+started+"'\nsleep 60\n")

	if err := os.Chmod(filepath.Join(bin, "git"), 0o700); err != nil {
		t.Fatal(err)
	}

	t.Setenv("PATH", bin+string(filepath.ListSeparator)+os.Getenv("PATH"))

	start := time.Now()
	err := CheckRepository(t.Context(), t.TempDir())

	if took := time.Since(start); took > checkLimit+2*time.Second {
		t.Errorf("CheckRepository() returned after %s, want it to stop at %s", took, checkLimit)
	}

	if err == nil || errors.Is(err, domain.ErrNotRepository) || errors.Is(err, domain.ErrNoGit) {
		t.Errorf("CheckRepository() = %v, want another error", err)
	}

	pid, err := os.ReadFile(started)
	if err != nil {
		t.Fatal(err)
	}

	// 偽の git は、自分のプロセスのグループの頭なので、グループに sleep が残っていれば 0 を送れる
	group, err := strconv.Atoi(strings.TrimSpace(string(pid)))
	if err != nil {
		t.Fatal(err)
	}

	// SIGKILL の後、親を失った sleep が init に引き取られて消えるまで、少し間がある
	deadline := time.Now().Add(2 * time.Second)
	for syscall.Kill(-group, 0) == nil {
		if time.Now().After(deadline) {
			t.Fatal("CheckRepository() left the processes of git")
		}

		time.Sleep(10 * time.Millisecond)
	}
}
