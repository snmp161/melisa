package executor

import (
	"fmt"
	"os"
	"runtime"
	"syscall"
)

const (
	prioProcess          = 0
	bestEffortIOClass    = 2
	bestEffortIOPriority = 4
)

func setProcessPriority(pid int) error {
	if err := syscall.Setpriority(prioProcess, pid, 10); err != nil {
		return fmt.Errorf("set CPU priority: %w", err)
	}
	sysCall := uintptr(251)
	if runtime.GOARCH == "arm64" {
		sysCall = 30
	}
	ioprio := uintptr(bestEffortIOClass<<13 | bestEffortIOPriority)
	if _, _, errno := syscall.Syscall(sysCall, uintptr(pid), ioprio, 0); errno != 0 {
		return fmt.Errorf("set I/O priority: %w", errno)
	}
	if err := os.WriteFile(fmt.Sprintf("/proc/%d/oom_score_adj", pid), []byte("500\n"), 0o600); err != nil {
		return fmt.Errorf("set OOM score adjustment: %w", err)
	}
	return nil
}
