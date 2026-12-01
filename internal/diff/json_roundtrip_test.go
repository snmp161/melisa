package diff

import (
	"cmp"
	"encoding/json"
	"github.com/snmp161/melisa/internal/report"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestLoadReportComparesTypedCPUAndMemoryChanges(t *testing.T) {
	baseline, err := LoadReport("../../testdata/report_1.1.0.json")
	if err != nil {
		t.Fatalf("LoadReport: %v", err)
	}
	currentCPU := extractCPU(baseline)
	currentMemory := extractMemory(baseline)
	if currentCPU == nil || currentMemory == nil {
		t.Fatal("typed CPU/memory payloads were not decoded")
	}

	encoded, err := json.Marshal(baseline)
	if err != nil {
		t.Fatalf("marshal baseline: %v", err)
	}
	var current report.Report
	if err := json.Unmarshal(encoded, &current); err != nil {
		t.Fatalf("clone report: %v", err)
	}
	current.Metadata.Timestamp = "2024-01-16T10:30:00Z"
	extractCPU(&current).UserPct = 55.5
	extractMemory(&current).MajorFaults = 100

	path := filepath.Join(t.TempDir(), "current.json")
	currentJSON, err := json.MarshalIndent(&current, "", "  ")
	if err != nil {
		t.Fatalf("marshal current: %v", err)
	}
	if err := os.WriteFile(path, currentJSON, 0o600); err != nil {
		t.Fatalf("write current: %v", err)
	}
	loadedCurrent, err := LoadReport(path)
	if err != nil {
		t.Fatalf("LoadReport current: %v", err)
	}

	comparison := Compare(baseline, loadedCurrent)
	changes := make(map[string]bool, len(comparison.Changes))
	for _, change := range comparison.Changes {
		changes[change.Category+"/"+change.Metric] = true
	}
	if !changes["cpu/user_pct"] {
		t.Error("CPU user_pct change is missing")
	}
	if !changes["memory/major_faults"] {
		t.Error("memory major_faults change is missing")
	}
	if !slices.IsSortedFunc(comparison.Changes, func(a, b MetricChange) int {
		return cmp.Or(cmp.Compare(a.Category, b.Category), cmp.Compare(a.Metric, b.Metric))
	}) {
		t.Fatal("changes are not sorted")
	}
}

func TestCompareIsDeterministic(t *testing.T) {
	baseline, err := LoadReport("../../testdata/report_1.1.0.json")
	if err != nil {
		t.Fatalf("LoadReport: %v", err)
	}
	encoded, err := json.Marshal(baseline)
	if err != nil {
		t.Fatalf("marshal baseline: %v", err)
	}
	var current report.Report
	if err := json.Unmarshal(encoded, &current); err != nil {
		t.Fatalf("clone report: %v", err)
	}
	current.Metadata.Timestamp = "after"
	extractCPU(&current).UserPct = 99

	first := Compare(baseline, &current)
	firstJSON, err := json.Marshal(first)
	if err != nil {
		t.Fatalf("marshal first diff: %v", err)
	}
	firstText := FormatDiff(first)
	for i := range 5 {
		next := Compare(baseline, &current)
		nextJSON, err := json.Marshal(next)
		if err != nil {
			t.Fatalf("marshal next diff: %v", err)
		}
		if string(nextJSON) != string(firstJSON) || FormatDiff(next) != firstText {
			t.Fatalf("comparison %d is not byte-identical", i)
		}
	}
}

func TestCompareCompatibilityWarnings(t *testing.T) {
	baseline := &report.Report{
		Metadata: report.Metadata{Hostname: "host-a", Profile: "quick", SchemaVersion: "1.1.0"},
		Summary:  report.Summary{Resources: map[string]report.USEMetric{}},
	}
	current := &report.Report{
		Metadata: report.Metadata{Hostname: "host-b", Profile: "deep", SchemaVersion: "2.0.0"},
		Summary:  report.Summary{Resources: map[string]report.USEMetric{}},
	}
	comparison := Compare(baseline, current)
	if len(comparison.Warnings) != 3 {
		t.Fatalf("warnings = %v", comparison.Warnings)
	}
	for _, want := range []string{"different hosts", "different profiles", "different schema versions"} {
		if !strings.Contains(strings.Join(comparison.Warnings, "\n"), want) {
			t.Errorf("missing warning %q: %v", want, comparison.Warnings)
		}
	}
	if output := FormatDiff(comparison); !strings.Contains(output, "WARNING: different hosts") {
		t.Errorf("text output is missing warnings: %s", output)
	}
}
