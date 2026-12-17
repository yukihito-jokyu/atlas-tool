package store

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"testing"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

const (
	childDirEnv = "ATLAS_STORE_CRASH_DIR"
	bigCalls    = 50000
)

// TestSaveInALoop は、TestKilledWhileSaving が別のプロセスとして動かし、止めるまで保存し続ける。
//
//nolint:paralleltest // 子のプロセスとしてだけ動く
func TestSaveInALoop(t *testing.T) {
	dir := os.Getenv(childDirEnv)
	if dir == "" {
		t.Skip("run by TestKilledWhileSaving")
	}

	s := New(dir)
	for round := 0; ; round++ {
		if err := s.SaveProjects([]domain.Project{{ID: strconv.Itoa(round), Dir: "/src/app"}}); err != nil {
			t.Fatal(err)
		}

		if err := s.SaveAnalysis("p1", bigAnalysis(round)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestKilledWhileSaving(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	for i := range 20 {
		//nolint:gosec // 自分のテストのバイナリを、子のプロセスとして動かす
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestSaveInALoop$")

		cmd.Env = append(os.Environ(), childDirEnv+"="+dir)

		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}

		waitForAnalysis(t, dir)
		time.Sleep(time.Duration(i*3) * time.Millisecond)

		if err := cmd.Process.Kill(); err != nil {
			t.Fatal(err)
		}

		if err := cmd.Wait(); err == nil {
			t.Fatal("the child process ended by itself")
		}

		checkWholeSave(t, dir)
	}
}

// 書くのに数ミリ秒かかる大きさにして、書いている途中で止まるようにする。
func bigAnalysis(round int) *domain.Analysis {
	a := &domain.Analysis{}
	for i := range bigCalls {
		a.Calls = append(a.Calls, domain.Call{
			Caller: fmt.Sprintf("example.com/app/p%d.F%d", round, i),
			Callee: "example.com/app/p.G",
			File:   "p/a.go",
			Line:   i,
			Order:  1,
			Kind:   domain.CallDirect,
		})
	}

	return a
}

func waitForAnalysis(t *testing.T, dir string) {
	t.Helper()

	for range 1000 {
		if _, err := New(dir).Analysis("p1"); err == nil {
			return
		}

		time.Sleep(5 * time.Millisecond)
	}

	t.Fatal("the child process saved nothing")
}

func checkWholeSave(t *testing.T, dir string) {
	t.Helper()

	s := New(dir)

	projects, err := s.Projects()
	if err != nil || len(projects) != 1 {
		t.Fatalf("Projects() after kill = %v, %v, want 1 project", projects, err)
	}

	got, err := s.Analysis("p1")
	if err != nil {
		t.Fatalf("Analysis() after kill: %v", err)
	}

	if len(got.Calls) != bigCalls {
		t.Fatalf("Analysis() after kill has %d calls, want %d", len(got.Calls), bigCalls)
	}

	var round int
	if _, err := fmt.Sscanf(got.Calls[0].Caller, "example.com/app/p%d.F0", &round); err != nil {
		t.Fatal(err)
	}

	if want := bigAnalysis(round).Calls[bigCalls-1]; got.Calls[bigCalls-1] != want {
		t.Fatalf("Analysis() after kill mixes saves: last call %+v, want %+v", got.Calls[bigCalls-1], want)
	}
}
