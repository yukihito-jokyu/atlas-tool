//go:build !unix

package git

import "os/exec"

// 端末から切り離す方法が OS ごとに違うので、unix のほかでは切り離さない。
func detach(*exec.Cmd) {}
