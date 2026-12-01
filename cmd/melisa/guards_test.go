package main

import (
	"testing"
	"time"
)

func TestCLIHostGuardOptions(t *testing.T) {
	cmd, captures := newTestRootCmd()
	cmd.SetArgs([]string{"collect", "--allow-expensive", "--max-parallel", "4", "--time-budget", "7s"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if !captures.options.AllowExpensive || captures.options.MaxParallel != 4 || captures.options.TimeBudget != "7s" {
		t.Fatalf("options = %+v", captures.options)
	}
	if !captures.receivedConfig.AllowExpensive || captures.receivedConfig.MaxParallel != 4 || captures.receivedConfig.TimeBudget != 7*time.Second {
		t.Fatalf("config = %+v", captures.receivedConfig)
	}
}

func TestCLIRejectsInvalidMaxParallel(t *testing.T) {
	cmd, captures := newTestRootCmd()
	cmd.SetArgs([]string{"collect", "--max-parallel", "33"})
	if err := cmd.Execute(); err == nil {
		t.Fatal("invalid max-parallel was accepted")
	}
	if captures.collectorCalls != 0 {
		t.Fatal("collector ran with invalid max-parallel")
	}
}
