//go:build unix

package gosource

import (
	"os/exec"
	"syscall"
)

// 端末から切り離し、killGroup で、子のグループのプロセスをまとめて止められるようにする。
func separate(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

func killGroup(cmd *exec.Cmd) {
	//nolint:errcheck // 自分で終わっていれば、止めるものがない
	syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
}
