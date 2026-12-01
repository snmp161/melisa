package output

import (
	"os"
	"strings"
	"testing"

	"github.com/snmp161/melisa/internal/report"
)

func TestSummaryGoldens(t *testing.T) {
	for _, name := range []string{"healthy", "degraded", "partial"} {
		t.Run(name, func(t *testing.T) {
			var output strings.Builder
			if err := WriteText(&output, summaryFixture(name), false); err != nil {
				t.Fatalf("WriteText: %v", err)
			}
			// #nosec G304 -- name comes from the fixed golden test table above.
			expected, err := os.ReadFile("testdata/summary_" + name + ".golden")
			if err != nil {
				t.Fatal(err)
			}
			if output.String() != string(expected) {
				t.Fatalf("summary mismatch\n--- got ---\n%s\n--- want ---\n%s", output.String(), expected)
			}
		})
	}
}

func TestSummaryColorAndLineWidth(t *testing.T) {
	var output strings.Builder
	if err := WriteText(&output, summaryFixture("degraded"), true); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "\x1b[31m") {
		t.Fatal("critical line is not colored")
	}
	for line := range strings.SplitSeq(output.String(), "\n") {
		visible := strings.NewReplacer("\x1b[31m", "", "\x1b[33m", "", "\x1b[32m", "", "\x1b[0m", "").Replace(line)
		if len([]rune(visible)) > summaryWidth {
			t.Errorf("line has %d columns: %q", len([]rune(visible)), visible)
		}
	}
}

func TestUseColorHonorsNoColorAndFiles(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	if UseColor("-") {
		t.Fatal("NO_COLOR was ignored")
	}
	t.Setenv("NO_COLOR", "1")
	if UseColor("-") {
		t.Fatal("NO_COLOR was ignored")
	}
	if UseColor("summary.txt") {
		t.Fatal("color was enabled for a file")
	}
}

func TestWriteTextRejectsNilReport(t *testing.T) {
	if err := WriteText(&strings.Builder{}, nil, false); err == nil {
		t.Fatal("nil report was accepted")
	}
}

func summaryFixture(name string) *report.Report {
	reportData := &report.Report{
		Metadata: report.Metadata{
			Hostname: "prod-01", KernelVersion: "6.8.0", CPUs: 8, MemoryGB: 32,
			Profile: "quick", Duration: "10s", SchemaVersion: "1.1.0", ContainerEnv: "host",
		},
		Summary: report.Summary{
			HealthScore: 95,
			Resources: map[string]report.USEMetric{
				"cpu": {Utilization: 40}, "memory": {Utilization: 50}, "disk": {Utilization: 20, Saturation: 1}, "network": {},
			},
		},
		Categories: map[string][]report.Result{},
	}
	if name == "degraded" {
		reportData.Summary.HealthScore = 55
		reportData.Summary.Resources["cpu"] = report.USEMetric{Utilization: 97, Saturation: 60, Errors: 2}
		reportData.Summary.Resources["network"] = report.USEMetric{Utilization: 60, Saturation: 20, Errors: 1}
		reportData.Summary.Anomalies = []report.Anomaly{
			{Severity: report.SeverityWarning, Category: report.CategoryNetwork, Metric: "tcp_retransmits", Message: "Retransmits", Value: "12.0", Threshold: "10.0"},
			{Severity: report.SeverityCritical, Category: report.CategoryCPU, Metric: "cpu_utilization", Message: "CPU saturated", Value: "97.0", Threshold: "95.0"},
		}
		reportData.Summary.Recommendations = []report.Recommendation{{Priority: 1, Title: "Investigate CPU saturation"}}
		reportData.Categories["process"] = []report.Result{{Data: &report.ProcessData{TopByCPU: []report.ProcessInfo{{PID: 42, Comm: "worker", CPUPct: 90, MemRSS: 128 * 1024 * 1024}}}}}
		reportData.Categories["network"] = []report.Result{{Collector: "tcpretrans", Tier: 2, Errors: []string{"BPF load failed"}, Truncated: true}}
	}
	if name == "partial" {
		reportData.Summary.HealthScore = 80
		reportData.Summary.Resources = map[string]report.USEMetric{"cpu": {Utilization: 10}}
		reportData.Categories["cpu"] = []report.Result{{Collector: "cpu_utilization", Tier: 1, Errors: []string{"permission_denied /sys/kernel/debug/sched"}}}
	}
	return reportData
}
