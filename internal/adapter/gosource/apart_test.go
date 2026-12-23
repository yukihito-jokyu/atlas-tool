package gosource

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/gob"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/yukihito-jokyu/atlas-tool/internal/domain"
)

const (
	serveApartArg = "serve-apart"
	// stuckApartArg の子は、孫のプロセスを起動し、つながりを調べる段階に入ったと知らせて、止められるまで終わらない
	stuckApartArg = "stuck-apart"
	sleepArg      = "sleep"
)

// LoadApart の子のプロセスには、このテストの実行ファイルを使う。
func TestMain(m *testing.M) {
	var arg string
	if len(os.Args) > 1 {
		arg = os.Args[1]
	}

	var err error

	switch arg {
	case serveApartArg:
		err = ServeApart(context.Background(), os.Stdin, os.Stdout)
	case stuckApartArg:
		err = serveStuck()
	case sleepArg:
		// select {} は、ほかに動く goroutine がないと、終わらせられる
		time.Sleep(time.Hour)
	default:
		m.Run()

		return
	}

	if err != nil {
		os.Exit(1)
	}
}

// ANA-20。子のプロセスで解析しても、同じ結果と進み具合を返す。
func TestLoadApartReturnsTheSameAnalysis(t *testing.T) {
	t.Parallel()

	dir := filepath.Join("..", "..", "..", "testdata", "sample")

	var wantStages, gotStages []domain.Progress

	want, err := LoadWithProgress(
		t.Context(),
		dir,
		domain.Scope{},
		func(p domain.Progress) { wantStages = append(wantStages, p) },
	)
	if err != nil {
		t.Fatal(err)
	}

	got, err := LoadApart(os.Args[0], serveApartArg)(t.Context(), dir, domain.Scope{}, func(p domain.Progress) {
		gotStages = append(gotStages, p)
	})
	if err != nil {
		t.Fatal(err)
	}

	// 空の一覧は gob で nil になるので、同じく gob を通したものと比べる
	if !reflect.DeepEqual(got, throughGob(t, want)) {
		t.Error("LoadApart() differs from LoadWithProgress()")
	}

	if !reflect.DeepEqual(gotStages, wantStages) {
		t.Errorf("LoadApart() reported %+v, want %+v", gotStages, wantStages)
	}
}

// ANA-13。子のプロセスの失敗も、理由を見分けられる。
func TestLoadApartPassesTheReasons(t *testing.T) {
	t.Parallel()

	load := LoadApart(os.Args[0], serveApartArg)

	for _, tt := range []struct {
		dir  string
		want error
	}{
		{t.TempDir(), domain.ErrNoGoMod},
		{filepath.Join(t.TempDir(), "missing"), fs.ErrNotExist},
	} {
		if _, err := load(t.Context(), tt.dir, domain.Scope{}, func(domain.Progress) {}); !errors.Is(err, tt.want) {
			t.Errorf("LoadApart(%s) error = %v, want %v", tt.dir, err, tt.want)
		}
	}
}

// ANA-20。つながりを調べる段階で止めると、その段階が終わるのを待たずに、子と孫のプロセスを止めて返る。
func TestLoadApartStopsTheProcessWhenCanceled(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	mark := rand.Text()
	report := func(p domain.Progress) {
		if p.Stage == domain.StageTraceCalls {
			cancel()
		}
	}

	done := make(chan error, 1)

	go func() {
		_, err := LoadApart(os.Args[0], stuckApartArg, mark)(ctx, t.TempDir(), domain.Scope{}, report)
		done <- err
	}()

	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("LoadApart() error = %v, want %v", err, context.Canceled)
		}

	case <-time.After(time.Minute):
		t.Fatal("LoadApart() did not return after being stopped")
	}

	assertNoProcess(t, mark)
}

// ANA-20、ANA-21。複数モジュールの解析を、go が動いている間に止めても、一時のフォルダ（go.work など）を残さない。
func TestLoadApartLeavesNoTempFolderWhenCanceled(t *testing.T) {
	// cgo のコンパイラを、呼ばれたと知らせて止まるものにし、go が動いている間に止める。
	// 割り込みで止まらないものにするのは、go が割り込みですぐ終わり、残ったコンパイラには、ほかに止める合図が来ないから。
	// 割り込みを無視しないコンパイラでも、macOS の sh（bash）は、待っている子が割り込みで終わらなければ、続きを動かす
	called := filepath.Join(t.TempDir(), "called")
	compiler := filepath.Join(t.TempDir(), "cc")
	script := "#!/bin/sh\ntrap '' INT\ntouch " + called + "\nsleep 60\n"
	//nolint:gosec // コンパイラの代わりに動かすので、実行できるようにする
	if err := os.WriteFile(compiler, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}

	t.Setenv("CC", compiler)
	t.Setenv("CGO_ENABLED", "1")

	// 前の実行の cgo の結果を go のキャッシュから使うと、コンパイラを呼ばない
	dir := writeModule(t, map[string]string{
		"one/go.mod": "module example.com/one\n\ngo 1.22\n",
		"one/a.go":   "package one\n\n// " + rand.Text() + "\n\nimport \"C\"\n",
		"two/go.mod": "module example.com/two\n\ngo 1.22\n",
		"two/b.go":   "package two\n",
	})

	temp := t.TempDir()
	t.Setenv("TMPDIR", temp)

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)

	go func() {
		_, err := LoadApart(os.Args[0], serveApartArg)(ctx, dir, domain.Scope{}, func(domain.Progress) {})
		done <- err
	}()

	for !exists(called) {
		select {
		case err := <-done:
			t.Fatalf("LoadApart() returned before go called the compiler: %v", err)
		case <-time.After(10 * time.Millisecond):
		}
	}

	cancel()

	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Errorf("LoadApart() error = %v, want %v", err, context.Canceled)
	}

	if left, err := os.ReadDir(temp); err != nil || len(left) != 0 {
		t.Errorf("temp folder after LoadApart() was canceled = %v, %v, want empty", left, err)
	}

	// go は子と別のプロセスグループで動くので、子のグループを止めるだけでは残り、消した一時のフォルダも作り直す
	assertNoProcess(t, compiler)
}

// ANA-20。go のグループを調べる ps が答えなくても、子が自分で終わるのを待つ期限（7 秒）より早く止まる。
func TestLoadApartStopsSoonWhenPsHangs(t *testing.T) {
	// 割り込みで止まらないコンパイラは、ps で調べられなければ残るので、テストの後に終わらせる
	bin := t.TempDir()
	called := filepath.Join(bin, "called")
	release := filepath.Join(bin, "release")
	compiler := filepath.Join(bin, "cc")
	script := "#!/bin/sh\ntrap '' INT\ntouch " + called + "\n" +
		"i=0\nwhile [ $i -lt 300 ] && [ ! -f " + release + " ]; do sleep 0.1; i=$((i+1)); done\n"
	//nolint:gosec // コンパイラの代わりに動かすので、実行できるようにする
	if err := os.WriteFile(compiler, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}

	//nolint:gosec // ps の代わりに動かすので、実行できるようにする
	if err := os.WriteFile(filepath.Join(bin, "ps"), []byte("#!/bin/sh\nexec sleep 30\n"), 0o700); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		//nolint:errcheck // 印のファイルを置くだけで、置けなくても 30 秒で終わる
		os.WriteFile(release, nil, 0o600)
	})

	t.Setenv("CC", compiler)
	t.Setenv("CGO_ENABLED", "1")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	dir := writeModule(t, map[string]string{
		"go.mod": "module example.com/one\n\ngo 1.22\n",
		"a.go":   "package one\n\n// " + rand.Text() + "\n\nimport \"C\"\n",
	})

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)

	go func() {
		_, err := LoadApart(os.Args[0], serveApartArg)(ctx, dir, domain.Scope{}, func(domain.Progress) {})
		done <- err
	}()

	for !exists(called) {
		select {
		case err := <-done:
			t.Fatalf("LoadApart() returned before go called the compiler: %v", err)
		case <-time.After(10 * time.Millisecond):
		}
	}

	start := time.Now()

	cancel()

	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Errorf("LoadApart() error = %v, want %v", err, context.Canceled)
	}

	if took := time.Since(start); took >= 5*time.Second {
		t.Errorf("LoadApart() took %v to stop, want less than 5s", took)
	}
}

// 止める合図を送っても、プロセスが消えるまでには少しかかるので、消えるまで見る。
// 期限は、残ったときに数十秒動き続ける、止まらないプロセスより短くする
func assertNoProcess(t *testing.T, mark string) {
	t.Helper()

	for deadline := time.Now().Add(10 * time.Second); ; {
		out, err := exec.CommandContext(t.Context(), "ps", "-A", "-ww", "-o", "command=").Output()
		if err != nil {
			t.Fatal(err)
		}

		if !strings.Contains(string(out), mark) {
			return
		}

		if time.Now().After(deadline) {
			t.Fatalf("processes with %s are left after being stopped", mark)
		}

		time.Sleep(100 * time.Millisecond)
	}
}

func throughGob(t *testing.T, analysis *domain.Analysis) *domain.Analysis {
	t.Helper()

	var b bytes.Buffer
	if err := gob.NewEncoder(&b).Encode(analysis); err != nil {
		t.Fatal(err)
	}

	var decoded domain.Analysis
	if err := gob.NewDecoder(&b).Decode(&decoded); err != nil {
		t.Fatal(err)
	}

	return &decoded
}

func serveStuck() error {
	var req apartRequest
	if err := gob.NewDecoder(os.Stdin).Decode(&req); err != nil {
		return fmt.Errorf("read request: %w", err)
	}

	//nolint:gosec // このテストの実行ファイルを、同じ印を付けて起動する
	if err := exec.Command(os.Args[0], append([]string{sleepArg}, os.Args[2:]...)...).Start(); err != nil {
		return fmt.Errorf("start sleeping process: %w", err)
	}

	tracing := apartMessage{Progress: &domain.Progress{Stage: domain.StageTraceCalls}}
	if err := gob.NewEncoder(os.Stdout).Encode(tracing); err != nil {
		return fmt.Errorf("write progress: %w", err)
	}

	time.Sleep(time.Hour)

	return nil
}
