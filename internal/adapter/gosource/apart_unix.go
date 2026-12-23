//go:build unix

package gosource

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// 端末から切り離し、killGroup で、子のグループのプロセスをまとめて止められるようにする。
func separate(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

func killGroup(cmd *exec.Cmd) {
	//nolint:errcheck // 自分で終わっていれば、止めるものがない
	syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
}

// ps を止めた後、出力が閉じるのを待つ長さ
const psWaitDelay = 100 * time.Millisecond

// childGroups は、このプロセスの子が動く、このプロセスと別のプロセスグループを返す。
// go を動かす外の部品（golang.org/x/tools）は、go を別のグループで動かし、止めるときは割り込みを 1 度送るだけで、go はすぐ終わる。
// 割り込みで止まらなかったコンパイラは、go が終わると、このプロセスから親子をたどって見つけられなくなるので、止める前に調べる。
// ps が答えなければ、調べずに止める。待つと、止めるのが遅れ、親が子を待つ期限を過ぎる
func childGroups(ctx context.Context) []int {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "ps", "-A", "-o", "pid=,ppid=,pgid=")
	// ps が出力を開いたままの子を残すと、ps を止めても出力が閉じず、Output が返らない
	cmd.WaitDelay = psWaitDelay

	out, err := cmd.Output()
	if err != nil {
		return nil
	}

	type proc struct{ pid, ppid, pgid int }

	var procs []proc

	// syscall.Getpgrp は aix と solaris にないので、自分のグループも ps の出力から取る
	self, own := os.Getpid(), 0

	for line := range strings.Lines(string(out)) {
		var p proc
		if _, err := fmt.Sscan(line, &p.pid, &p.ppid, &p.pgid); err != nil {
			continue
		}

		procs = append(procs, p)

		if p.pid == self {
			own = p.pgid
		}
	}

	// 自分のグループがわからなければ、自分のグループごと止めてしまうので、調べずに止める
	if own == 0 {
		return nil
	}

	var groups []int

	for _, p := range procs {
		if p.ppid == self && p.pgid != own {
			groups = append(groups, p.pgid)
		}
	}

	return groups
}

// 止めるのは、グループの番号が、中のプロセスが消えて別のものに使われる前にする
func killGroups(groups []int) {
	for _, g := range groups {
		//nolint:errcheck // 自分で終わっていれば、止めるものがない
		syscall.Kill(-g, syscall.SIGKILL)
	}
}
