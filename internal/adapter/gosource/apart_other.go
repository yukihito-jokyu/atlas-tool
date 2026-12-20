//go:build !unix

package gosource

import "os/exec"

// プロセスをまとめて止める方法が OS ごとに違うので、unix のほかでは子のプロセスだけを止める。
func separate(*exec.Cmd) {}

func killGroup(*exec.Cmd) {}
