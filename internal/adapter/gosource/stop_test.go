package gosource

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

// PRJ-16。呼び出しを調べる段階は ctx を見ない部品を使うので、止めたら、その段階が終わるのを待たずに返る。
func TestLoadReturnsWithoutWaitingForTheStageWhenStopped(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	stopped := make(chan struct{})
	release := make(chan struct{})

	t.Cleanup(func() { close(release) })

	// 段階に入ったところで止め、その段階を、テストが終わるまで進めない
	report := func(p domain.Progress) {
		if p.Stage != domain.StageTraceCalls {
			return
		}

		cancel()
		close(stopped)
		<-release
	}

	done := make(chan error, 1)

	go func() {
		_, err := LoadWithProgress(ctx, filepath.Join("..", "..", "..", "testdata", "sample"), domain.Scope{}, report)
		done <- err
	}()

	<-stopped

	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("LoadWithProgress() error = %v, want %v", err, context.Canceled)
		}

	case <-time.After(10 * time.Second):
		t.Fatal("LoadWithProgress() waited for the stage after being stopped")
	}
}
