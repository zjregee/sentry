//go:build windows

package claude

import (
	"os"
	"os/exec"
)

func setProcessGroup(cmd *exec.Cmd) {}

func requestTermination(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = cmd.Process.Signal(os.Interrupt)
}

func forceKill(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = cmd.Process.Kill()
}
