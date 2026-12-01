package bcc

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	basecollector "github.com/snmp161/melisa/internal/collector"
	"github.com/snmp161/melisa/internal/executor"
)

type fakeBCCExecutor struct {
	raw       *executor.RawOutput
	err       error
	available bool
}

func (f *fakeBCCExecutor) Run(context.Context, string, []string, time.Duration) (*executor.RawOutput, error) {
	return f.raw, f.err
}

func (f *fakeBCCExecutor) Available(string) bool {
	return f.available
}

func newFakeBCCCollector(t *testing.T, tool string, fake *fakeBCCExecutor) *BCCCollector {
	t.Helper()
	collector, err := NewBCCCollector(tool, fake)
	if err != nil {
		t.Fatalf("NewBCCCollector: %v", err)
	}
	collector.checkPrivileges = func() error { return nil }
	return collector
}

func TestBCCCollectorClassifiesToolOutcomes(t *testing.T) {
	tests := []struct {
		name        string
		raw         *executor.RawOutput
		wantError   string
		wantNoError bool
	}{
		{name: "clean exit", raw: &executor.RawOutput{ExitCode: 0}, wantNoError: true},
		{name: "deadline stop keeps partial output", raw: &executor.RawOutput{ExitCode: -1, StoppedByContext: true, Stderr: "Traceback\nRuntimeError: stopped"}, wantNoError: true},
		{name: "argument error", raw: &executor.RawOutput{ExitCode: 2, Stderr: "usage: opensnoop\nerror: unrecognized arguments: -x"}, wantError: "argument error:"},
		{name: "BPF compile failure", raw: &executor.RawOutput{ExitCode: 1, Stderr: "Failed to compile BPF module\ncompiler output"}, wantError: "BPF compile/load failure:"},
		{name: "permission error", raw: &executor.RawOutput{ExitCode: 1, Stderr: "Traceback\nPermissionError: [Errno 13] Permission denied"}, wantError: "permission error:"},
		{name: "Python exception", raw: &executor.RawOutput{ExitCode: 1, Stderr: "Traceback (most recent call last):\n  File \"tool\", line 1\nRuntimeError: boom"}, wantError: "Python exception: RuntimeError: boom"},
		{name: "other non-zero exit", raw: &executor.RawOutput{ExitCode: 42, Stderr: "first line\nlast failure"}, wantError: "tool exited with code 42: last failure"},
		{name: "empty non-zero exit", raw: &executor.RawOutput{ExitCode: 7}, wantError: "tool exited with code 7 without an error message"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeBCCExecutor{raw: tt.raw, available: true}
			collector := newFakeBCCCollector(t, "opensnoop", fake)
			result, err := collector.Collect(context.Background(), basecollector.DefaultConfig())
			if err != nil {
				t.Fatalf("Collect: %v", err)
			}
			if tt.wantNoError && len(result.Errors) != 0 {
				t.Fatalf("unexpected errors: %v", result.Errors)
			}
			if tt.wantError != "" {
				if len(result.Errors) == 0 || !strings.Contains(result.Errors[0], tt.wantError) {
					t.Fatalf("errors = %v, want substring %q", result.Errors, tt.wantError)
				}
				if strings.Contains(result.Errors[0], "\n") || len([]rune(result.Errors[0])) > maxToolErrorLength {
					t.Fatalf("error is not a bounded single line: %q", result.Errors[0])
				}
			}
		})
	}
}

func TestBCCCollectorPropagatesTruncation(t *testing.T) {
	fake := &fakeBCCExecutor{raw: &executor.RawOutput{Truncated: true}, available: true}
	collector := newFakeBCCCollector(t, "opensnoop", fake)
	result, err := collector.Collect(context.Background(), basecollector.DefaultConfig())
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if !result.Truncated {
		t.Fatal("result is not marked truncated")
	}
	if len(result.Errors) != 1 || !strings.Contains(result.Errors[0], "truncated") {
		t.Fatalf("errors = %v, want truncation warning", result.Errors)
	}
}

func TestBCCCollectorBoundsFailureSummary(t *testing.T) {
	fake := &fakeBCCExecutor{raw: &executor.RawOutput{ExitCode: 1, Stderr: strings.Repeat("x", 1000)}, available: true}
	collector := newFakeBCCCollector(t, "opensnoop", fake)
	result, err := collector.Collect(context.Background(), basecollector.DefaultConfig())
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if len(result.Errors) != 1 || len([]rune(result.Errors[0])) != maxToolErrorLength {
		t.Fatalf("unexpected bounded errors: %v", result.Errors)
	}
}

func TestBCCCollectorDistinguishesNoDataAndMalformedHistogram(t *testing.T) {
	tests := []struct {
		name    string
		stdout  string
		wantErr bool
	}{
		{name: "no activity", stdout: "Tracing block device I/O... Hit Ctrl-C to end.\nusecs : count distribution\n"},
		{name: "malformed", stdout: "this is not a histogram", wantErr: true},
		{name: "malformed bucket", stdout: "usecs : count distribution\n0 -> nope : 1 |*|\n", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeBCCExecutor{raw: &executor.RawOutput{Stdout: tt.stdout}, available: true}
			collector := newFakeBCCCollector(t, "biolatency", fake)
			result, err := collector.Collect(context.Background(), basecollector.DefaultConfig())
			if err != nil {
				t.Fatalf("Collect: %v", err)
			}
			if tt.wantErr != (len(result.Errors) > 0) {
				t.Fatalf("errors = %v, wantErr=%v", result.Errors, tt.wantErr)
			}
		})
	}
}

func TestBCCCollectorAvailability(t *testing.T) {
	fake := &fakeBCCExecutor{available: false}
	collector := newFakeBCCCollector(t, "opensnoop", fake)
	if got := collector.Available(); got.Tier != 0 || !strings.Contains(got.Reason, "not found") {
		t.Fatalf("missing binary availability = %+v", got)
	}

	fake.available = true
	collector.checkPrivileges = func() error { return errors.New("capabilities missing") }
	if got := collector.Available(); got.Tier != 0 || !strings.Contains(got.Reason, "capabilities missing") {
		t.Fatalf("privilege availability = %+v", got)
	}

	collector.checkPrivileges = func() error { return nil }
	if got := collector.Available(); got.Tier != 2 {
		t.Fatalf("available tier = %+v, want Tier 2", got)
	}
}

func TestBCCCollectorIdentity(t *testing.T) {
	collector := newFakeBCCCollector(t, "opensnoop", &fakeBCCExecutor{available: true})
	if collector.Name() != "opensnoop" || collector.Category() != "process" {
		t.Fatalf("identity = %s/%s", collector.Name(), collector.Category())
	}
}
