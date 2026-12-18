//go:build unix

package gosource

import (
	"os/exec"
	"syscall"
)

// 端末から切り離し、止めるときは、子の下で動く go list とコンパイラもまとめて止める。
func separate(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Cancel = func() error {
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}
