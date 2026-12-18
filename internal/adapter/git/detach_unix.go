//go:build unix

package git

import (
	"os/exec"
	"syscall"
)

// 端末から切り離すと、ssh は /dev/tty を開けないので、鍵のパスフレーズやホストの鍵を尋ねずに失敗する。
// 利用者の core.sshCommand を残すため、BatchMode を付けた ssh に置き換えることはしない。
// 止めるときは、git の下で動く git-remote-http や ssh もまとめて止める。
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Cancel = func() error {
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}
