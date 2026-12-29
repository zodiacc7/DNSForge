//go:build !windows

package core

import "os/exec"

func configureChildProcess(cmd *exec.Cmd) {}

func attachChildProcess(cmd *exec.Cmd) (func(), error) {
	return func() {}, nil
}
