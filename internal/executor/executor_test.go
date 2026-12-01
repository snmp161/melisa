package executor

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/snmp161/melisa/internal/logging"
	"github.com/snmp161/melisa/internal/observer"
)

func TestProcessExecutorReturnsNonZeroExitForClassification(t *testing.T) {
	raw, err := NewProcessExecutorWithLogger(false, nil).Run(context.Background(), "sleep", []string{"not-a-duration"}, time.Second)
	if err != nil {
		t.Fatalf("Run returned an execution error instead of classifiable output: %v", err)
	}
	if raw.ExitCode == 0 {
		t.Fatalf("ExitCode = %d, want non-zero", raw.ExitCode)
	}
	if raw.Stderr == "" {
		t.Fatal("expected stderr from invalid sleep invocation")
	}
}

func TestProcessExecutorMarksContextStop(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	raw, err := NewProcessExecutorWithLogger(false, nil).Run(ctx, "sleep", []string{"30"}, time.Second)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !raw.StoppedByContext {
		t.Fatal("process was not marked as stopped by context")
	}
	if ctx.Err() == nil {
		t.Fatal("expected context deadline")
	}
}

func TestProcessExecutorRegistersPIDDuringExecution(t *testing.T) {
	tracker := observer.NewPIDTracker()
	ctx, cancel := context.WithCancel(WithPIDTracker(context.Background(), tracker))
	defer cancel()

	type runResult struct {
		raw *RawOutput
		err error
	}
	done := make(chan runResult, 1)
	go func() {
		raw, err := NewProcessExecutorWithLogger(false, nil).Run(ctx, "sleep", []string{"30"}, time.Second)
		done <- runResult{raw: raw, err: err}
	}()

	deadline := time.Now().Add(2 * time.Second)
	for tracker.ChildCount() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if tracker.ChildCount() != 1 {
		cancel()
		<-done
		t.Fatal("child PID was not registered during execution")
	}

	cancel()
	result := <-done
	if result.err != nil {
		t.Fatalf("Run: %v", result.err)
	}
	if result.raw == nil || !result.raw.StoppedByContext {
		t.Fatalf("unexpected run result: %+v", result.raw)
	}
	if tracker.ChildCount() != 1 || !tracker.IsOwnPID(result.raw.PID) {
		t.Fatal("child PID was removed before the collection phase ended")
	}
}

func TestProcessExecutorEscalatesToSIGKILL(t *testing.T) {
	executor := NewProcessExecutorWithLogger(false, nil)
	if !executor.Available("python3") {
		t.Skip("python3 is not installed in an allowed system path")
	}
	if executor.Available("definitely-not-a-real-bcc-tool") {
		t.Fatal("unexpected binary resolved")
	}
	executor.gracefulShutdownTimeout = 50 * time.Millisecond

	ready := filepath.Join(t.TempDir(), "ready")
	script := fmt.Sprintf("import signal,time\nsignal.signal(signal.SIGINT, signal.SIG_IGN)\nopen(%q, 'w').close()\ntime.sleep(30)\n", ready)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	type runResult struct {
		raw *RawOutput
		err error
	}
	done := make(chan runResult, 1)
	start := time.Now()
	go func() {
		raw, err := executor.Run(ctx, "python3", []string{"-c", script}, time.Second)
		done <- runResult{raw: raw, err: err}
	}()

	deadline := time.Now().Add(2 * time.Second)
	for {
		if _, err := os.Stat(ready); err == nil {
			break
		}
		if time.Now().After(deadline) {
			cancel()
			<-done
			t.Fatal("helper did not become ready")
		}
		time.Sleep(10 * time.Millisecond)
	}

	cancel()
	result := <-done
	if result.err != nil {
		t.Fatalf("Run: %v", result.err)
	}
	if result.raw == nil || !result.raw.StoppedByContext {
		t.Fatalf("unexpected run result: %+v", result.raw)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("SIGKILL escalation took %v", elapsed)
	}
}

func TestLimitedWriter(t *testing.T) {
	var output bytes.Buffer
	writer := &LimitedWriter{W: &output, N: 4}
	if _, err := writer.Write([]byte("abcdef")); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if output.String() != "abcd" || !writer.Truncated {
		t.Fatalf("output = %q, truncated = %v", output.String(), writer.Truncated)
	}
	if _, err := writer.Write([]byte("e")); err != nil {
		t.Fatalf("Write after cap: %v", err)
	}
	if output.String() != "abcd" {
		t.Fatalf("output changed after cap: %q", output.String())
	}
}

func TestProcessExecutorLoggerHonorsQuiet(t *testing.T) {
	var quiet bytes.Buffer
	executor := NewProcessExecutorWithLogger(false, logging.New(&quiet, true, false))
	if _, err := executor.Run(context.Background(), "sleep", []string{"not-a-duration"}, time.Second); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if quiet.Len() != 0 {
		t.Fatalf("quiet logger output = %q", quiet.String())
	}

	var loud bytes.Buffer
	executor = NewProcessExecutorWithLogger(false, logging.New(&loud, false, false))
	if _, err := executor.Run(context.Background(), "sleep", []string{"not-a-duration"}, time.Second); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if loud.Len() == 0 {
		t.Fatal("expected diagnostic output with logging enabled")
	}
}
