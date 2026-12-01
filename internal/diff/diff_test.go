package diff

import (
	"github.com/snmp161/melisa/internal/report"
	"os"
	"path/filepath"
	"testing"
)

func TestCompareReports(t *testing.T) {
	baseline := &report.Report{
		Metadata: report.Metadata{Timestamp: "2024-01-01T00:00:00Z"},
		Summary: report.Summary{
			HealthScore: 80,
			Resources: map[string]report.USEMetric{
				"cpu":    {Utilization: 40, Saturation: 0},
				"memory": {Utilization: 50, Saturation: 5},
			},
		},
		Categories: map[string][]report.Result{},
	}

	current := &report.Report{
		Metadata: report.Metadata{Timestamp: "2024-01-02T00:00:00Z"},
		Summary: report.Summary{
			HealthScore: 60,
			Resources: map[string]report.USEMetric{
				"cpu":    {Utilization: 90, Saturation: 20},
				"memory": {Utilization: 55, Saturation: 5},
			},
		},
		Categories: map[string][]report.Result{},
	}

	diff := Compare(baseline, current)

	if diff.HealthDelta != -20 {
		t.Errorf("health delta = %d, want -20", diff.HealthDelta)
	}
	if diff.Regressions == 0 {
		t.Error("expected regressions for CPU increase")
	}
	if len(diff.Changes) == 0 {
		t.Fatal("no changes detected")
	}

	// CPU utilization should be a regression
	found := false
	for _, c := range diff.Changes {
		if c.Category == "cpu" && c.Metric == "utilization" {
			found = true
			if c.Direction != "regression" {
				t.Errorf("cpu util direction = %q, want regression", c.Direction)
			}
			if c.Significance != "high" {
				t.Errorf("cpu util significance = %q, want high (125%% change)", c.Significance)
			}
		}
	}
	if !found {
		t.Error("missing CPU utilization change")
	}
}

func TestCompareIdentical(t *testing.T) {
	reportData := &report.Report{
		Metadata: report.Metadata{Timestamp: "2024-01-01T00:00:00Z"},
		Summary: report.Summary{
			HealthScore: 90,
			Resources: map[string]report.USEMetric{
				"cpu": {Utilization: 50, Saturation: 0},
			},
		},
		Categories: map[string][]report.Result{},
	}

	diff := Compare(reportData, reportData)
	if diff.HealthDelta != 0 {
		t.Errorf("health delta = %d, want 0", diff.HealthDelta)
	}
	if diff.Regressions != 0 {
		t.Errorf("regressions = %d, want 0 for identical reports", diff.Regressions)
	}
}

func TestCompareImprovement(t *testing.T) {
	baseline := &report.Report{
		Metadata: report.Metadata{Timestamp: "before"},
		Summary: report.Summary{
			HealthScore: 50,
			Resources: map[string]report.USEMetric{
				"cpu": {Utilization: 90, Saturation: 30, Errors: 100},
			},
		},
		Categories: map[string][]report.Result{},
	}

	current := &report.Report{
		Metadata: report.Metadata{Timestamp: "after"},
		Summary: report.Summary{
			HealthScore: 95,
			Resources: map[string]report.USEMetric{
				"cpu": {Utilization: 30, Saturation: 0, Errors: 0},
			},
		},
		Categories: map[string][]report.Result{},
	}

	diff := Compare(baseline, current)
	if diff.HealthDelta <= 0 {
		t.Errorf("health delta = %d, want positive", diff.HealthDelta)
	}
	if diff.Improvements == 0 {
		t.Error("expected improvements")
	}
}

func TestFormatDiff(t *testing.T) {
	diff := &DiffReport{
		Baseline:     "2024-01-01",
		Current:      "2024-01-02",
		HealthDelta:  -15,
		Regressions:  2,
		Improvements: 1,
		Changes: []MetricChange{
			{Category: "cpu", Metric: "utilization", OldValue: 40, NewValue: 90, DeltaPct: 125, Direction: "regression", Significance: "high"},
			{Category: "memory", Metric: "saturation", OldValue: 5, NewValue: 30, DeltaPct: 500, Direction: "regression", Significance: "high"},
			{Category: "disk", Metric: "utilization", OldValue: 80, NewValue: 40, DeltaPct: -50, Direction: "improvement", Significance: "high"},
		},
	}

	output := FormatDiff(diff)
	if output == "" {
		t.Fatal("empty diff output")
	}
	if len(output) < 50 {
		t.Error("diff output too short")
	}
}

func TestLegacyMelisaiReportCompatibility(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.json")
	data := []byte(`{
		"metadata": {"tool": "melisai", "schema_version": "` + report.SchemaVersion + `", "timestamp": "before"},
		"categories": {},
		"summary": {"health_score": 80, "anomalies": [], "resources": {}}
	}`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}

	legacy, err := LoadReport(path)
	if err != nil {
		t.Fatalf("LoadReport: %v", err)
	}
	if legacy.Metadata.Tool != "melisai" {
		t.Fatalf("legacy tool = %q, want melisai", legacy.Metadata.Tool)
	}

	current := &report.Report{
		Metadata:   report.Metadata{Tool: "melisa", Timestamp: "after"},
		Summary:    report.Summary{HealthScore: 90, Resources: map[string]report.USEMetric{}},
		Categories: map[string][]report.Result{},
	}
	if got := Compare(legacy, current).HealthDelta; got != 10 {
		t.Errorf("health delta = %d, want 10", got)
	}
}
