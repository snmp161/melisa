package executor

import (
	"context"
	"testing"
	"time"
)

func TestProcessExecutorAdjustsChildPriority(t *testing.T) {
	executor := NewProcessExecutorWithLogger(false, nil)
	var priorityPID int
	executor.setPriority = func(pid int) error {
		priorityPID = pid
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	raw, err := executor.Run(ctx, "sleep", []string{"1"}, time.Second)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if priorityPID == 0 || priorityPID != raw.PID {
		t.Fatalf("priority PID = %d, raw PID = %d", priorityPID, raw.PID)
	}
}
