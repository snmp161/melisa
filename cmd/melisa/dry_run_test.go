package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/snmp161/melisa/internal/output"
)

func TestCLIDryRunDoesNotCollect(t *testing.T) {
	cmd, captures := newTestRootCmd()
	path := filepath.Join(t.TempDir(), "plan.json")
	cmd.SetArgs([]string{"collect", "--dry-run", "--duration", "2s", "--format", "json", "-o", path})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if captures.collectCalls != 0 || captures.collectorCalls != 0 {
		t.Fatal("dry-run started collection")
	}
	// #nosec G304 -- the path is created by this test in t.TempDir.
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var plan output.CollectionPlan
	if err := json.Unmarshal(data, &plan); err != nil {
		t.Fatal(err)
	}
	if plan.ExpectedDuration != "2s" || len(plan.Collectors) == 0 {
		t.Fatalf("plan = %+v", plan)
	}
}
