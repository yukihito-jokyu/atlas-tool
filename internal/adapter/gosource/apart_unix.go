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

// childGroups は、このプロセスの子が動く、このプロセスと別のプロセスグループを返す。
// go を動かす外の部品（golang.org/x/tools）は、go を別のグループで動かし、止めるときは割り込みを 1 度送るだけで、go はすぐ終わる。
// 割り込みで止まらなかったコンパイラは、go が終わると、このプロセスから親子をたどって見つけられなくなるので、止める前に調べる。
// ps が答えなければ、調べずに止める。待つと、止めるのが遅れ、親が子を待つ期限を過ぎる
func childGroups(ctx context.Context) []int {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()

	out, err := exec.CommandContext(ctx, "ps", "-A", "-o", "pid=,ppid=,pgid=").Output()
	if err != nil {
		return nil
	}

	self, own := os.Getpid(), syscall.Getpgrp()

	var groups []int

	for line := range strings.Lines(string(out)) {
		var pid, ppid, pgid int
		if _, err := fmt.Sscan(line, &pid, &ppid, &pgid); err == nil && ppid == self && pgid != own {
			groups = append(groups, pgid)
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
