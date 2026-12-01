package output

import (
	"github.com/snmp161/melisa/internal/report"
	"os"
	"path/filepath"
	"testing"
)

func TestWriteJSONToFile(t *testing.T) {
	reportData := &report.Report{
		Metadata: report.Metadata{
			Tool:          "melisa",
			Version:       "0.1.0",
			SchemaVersion: report.SchemaVersion,
			Hostname:      "test",
			Profile:       "quick",
		},
		Categories: map[string][]report.Result{},
		Summary: report.Summary{
			HealthScore: 100,
			Anomalies:   []report.Anomaly{},
			Resources:   map[string]report.USEMetric{},
		},
	}

	tmpDir := t.TempDir()
	outPath := filepath.Join(tmpDir, "report.json")

	if err := WriteJSON(reportData, outPath); err != nil {
		t.Fatalf("WriteJSON: %v", err)
	}

	// Verify file exists and has content
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}

	if len(data) < 10 {
		t.Error("output file too small")
	}

	content := string(data)
	if !containsStr(content, `"schema_version": "`+report.SchemaVersion+`"`) {
		t.Error("output missing schema_version")
	}
	if !containsStr(content, `"health_score": 100`) {
		t.Error("output missing health_score")
	}
}

func TestWriteJSONStdout(t *testing.T) {
	reportData := &report.Report{
		Metadata: report.Metadata{
			Tool: "melisa",
		},
		Categories: map[string][]report.Result{},
		Summary: report.Summary{
			Resources: map[string]report.USEMetric{},
		},
	}

	// "-" means stdout; this should not error
	// Redirect stdout to verify
	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	err := WriteJSON(reportData, "-")

	if err := w.Close(); err != nil {
		t.Fatalf("close stdout writer: %v", err)
	}
	os.Stdout = oldStdout

	if err != nil {
		t.Fatalf("WriteJSON to stdout: %v", err)
	}

	buf := make([]byte, 4096)
	n, _ := r.Read(buf)
	if n == 0 {
		t.Error("no output to stdout")
	}
}

func containsStr(s, substr string) bool {
	for i := 0; i+len(substr) <= len(s); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
