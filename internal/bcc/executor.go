package bcc

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/snmp161/melisa/internal/executor"
	"github.com/snmp161/melisa/internal/logging"
)

// BCCExecutor resolves BCC's optional -bpfcc binary suffix and delegates
// security-checked execution to the generic process executor.
type BCCExecutor struct {
	runner        executor.Executor
	resolveBinary func(...string) (string, error)
}

func NewBCCExecutor(_ bool) *BCCExecutor {
	return NewBCCExecutorWithLogger(false, nil)
}

func NewBCCExecutorWithLogger(_ bool, logger *logging.Logger) *BCCExecutor {
	security := executor.NewSecurityChecker()
	return &BCCExecutor{
		runner:        executor.NewProcessExecutorWithLogger(false, logger),
		resolveBinary: security.ResolveAnyBinary,
	}
}

func (e *BCCExecutor) Run(ctx context.Context, tool string, args []string, duration time.Duration) (*executor.RawOutput, error) {
	binary, err := e.resolveBinary(tool, tool+"-bpfcc")
	if err != nil {
		return nil, fmt.Errorf("security check for %q: %w", tool, err)
	}
	return e.runner.Run(ctx, binary, args, duration)
}

// Version returns the installed BCC version without invoking a shell.
func (e *BCCExecutor) Version(ctx context.Context) (string, error) {
	output, err := e.Run(ctx, "bpfcc", []string{"--version"}, 2*time.Second)
	if err != nil {
		return "", err
	}
	if output.ExitCode != 0 {
		return "", fmt.Errorf("bpfcc --version exited with code %d: %s", output.ExitCode, strings.TrimSpace(output.Stderr))
	}
	version := strings.TrimSpace(output.Stdout)
	if version == "" {
		return "", fmt.Errorf("bpfcc --version returned empty output")
	}
	return version, nil
}

func (e *BCCExecutor) Available(tool string) bool {
	_, err := e.resolveBinary(tool, tool+"-bpfcc")
	return err == nil
}
