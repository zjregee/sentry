package claude

import (
	"os/exec"
	"time"
)

func terminateProcess(cmd *exec.Cmd, done <-chan error, grace time.Duration) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	requestTermination(cmd)
	if done == nil {
		time.Sleep(grace)
		forceKill(cmd)
		return
	}
	timer := time.NewTimer(grace)
	defer timer.Stop()
	select {
	case <-done:
		return
	case <-timer.C:
		forceKill(cmd)
	}
}
