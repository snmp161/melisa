package observer

import (
	"context"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestHelperCPUBurnProcess(_ *testing.T) {
	if os.Getenv("MELISA_TEST_CPU_BURN") != "1" {
		return
	}
	deadline := time.Now().Add(150 * time.Millisecond)
	for time.Now().Before(deadline) {
	}
	os.Exit(0)
}

func TestSnapshotAfterAccountsReapedChildren(t *testing.T) {
	tracker := NewPIDTracker()
	tracker.SnapshotBefore()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// #nosec G204,G702 -- the test executes its own binary with fixed arguments.
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestHelperCPUBurnProcess$")
	cmd.Env = append(os.Environ(), "MELISA_TEST_CPU_BURN=1")
	if err := cmd.Start(); err != nil {
		t.Fatalf("start helper: %v", err)
	}
	pid := cmd.Process.Pid
	tracker.Add(pid, "cpu-burn-helper")
	if !tracker.IsOwnPID(pid) {
		t.Fatal("child PID is not visible while the helper is running")
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("wait helper: %v", err)
	}

	summary := tracker.SnapshotAfter()
	if len(summary.ChildPIDs) != 1 || summary.ChildPIDs[0] != pid {
		t.Fatalf("child PIDs = %v, want [%d]", summary.ChildPIDs, pid)
	}
	if got := summary.CPUUserMs + summary.CPUSystemMs; got < 50 {
		t.Fatalf("self+child CPU = %dms, want at least 50ms", got)
	}
	if summary.MemoryRSSBytes <= 0 {
		t.Fatal("self+peak-child RSS is zero")
	}

	tracker.Clear()
	if tracker.ChildCount() != 0 {
		t.Fatal("child PIDs were not cleared after the snapshot")
	}
}
