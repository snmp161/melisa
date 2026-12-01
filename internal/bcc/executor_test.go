package bcc

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/snmp161/melisa/internal/executor"
)

type recordingProcessExecutor struct {
	tool string
}

func (e *recordingProcessExecutor) Run(_ context.Context, tool string, _ []string, _ time.Duration) (*executor.RawOutput, error) {
	e.tool = tool
	return &executor.RawOutput{}, nil
}

func (*recordingProcessExecutor) Available(string) bool { return true }

func TestBCCExecutorResolvesBPFCCCandidates(t *testing.T) {
	runner := &recordingProcessExecutor{}
	var names []string
	executor := &BCCExecutor{
		runner: runner,
		resolveBinary: func(candidates ...string) (string, error) {
			names = slices.Clone(candidates)
			return "/usr/bin/opensnoop-bpfcc", nil
		},
	}
	if _, err := executor.Run(context.Background(), "opensnoop", nil, time.Second); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !slices.Equal(names, []string{"opensnoop", "opensnoop-bpfcc"}) {
		t.Fatalf("candidates = %v", names)
	}
	if runner.tool != "/usr/bin/opensnoop-bpfcc" {
		t.Fatalf("resolved binary = %q", runner.tool)
	}
	if !executor.Available("opensnoop") {
		t.Fatal("resolved BCC binary is unavailable")
	}
}

func TestBCCExecutorReportsResolutionFailure(t *testing.T) {
	executor := &BCCExecutor{
		runner: &recordingProcessExecutor{},
		resolveBinary: func(...string) (string, error) {
			return "", errors.New("not found")
		},
	}
	if _, err := executor.Run(context.Background(), "missing", nil, time.Second); err == nil || !strings.Contains(err.Error(), "security check") {
		t.Fatalf("Run error = %v", err)
	}
	if executor.Available("missing") {
		t.Fatal("missing BCC binary is available")
	}
}

type versionProcessExecutor struct {
	raw *executor.RawOutput
}

func (e *versionProcessExecutor) Run(context.Context, string, []string, time.Duration) (*executor.RawOutput, error) {
	return e.raw, nil
}

func (*versionProcessExecutor) Available(string) bool { return true }

func TestBCCExecutorVersion(t *testing.T) {
	executor := &BCCExecutor{
		runner: &versionProcessExecutor{raw: &executor.RawOutput{Stdout: "BCC 0.29.0\n"}},
		resolveBinary: func(...string) (string, error) {
			return "/usr/bin/bpfcc", nil
		},
	}
	version, err := executor.Version(context.Background())
	if err != nil || version != "BCC 0.29.0" {
		t.Fatalf("Version = %q, %v", version, err)
	}
}
