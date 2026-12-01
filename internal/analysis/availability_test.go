package analysis

import (
	"github.com/snmp161/melisa/internal/report"
	"testing"
)

func availabilityReport(category string, data any) *report.Report {
	return &report.Report{Categories: map[string][]report.Result{category: {{Data: data}}}}
}

func TestPSIRulesSkipUnavailableSources(t *testing.T) {
	unavailable := false
	available := true
	tests := []struct {
		name      string
		metric    string
		report    *report.Report
		wantValue float64
	}{
		{name: "cpu unavailable", metric: "cpu_psi_pressure", report: availabilityReport("cpu", &report.CPUData{PSISome10: 10, PSIAvailable: &unavailable})},
		{name: "io unavailable", metric: "io_psi_pressure", report: availabilityReport("disk", &report.DiskData{PSISome10: 10, PSIAvailable: &unavailable})},
		{name: "memory unavailable", metric: "memory_psi_pressure", report: availabilityReport("memory", &report.MemoryData{PSISome10: 10, PSIAvailable: &unavailable})},
		{name: "measured zero", metric: "cpu_psi_pressure", report: availabilityReport("cpu", &report.CPUData{PSISome10: 0, PSIAvailable: &available})},
		{name: "pressure", metric: "cpu_psi_pressure", report: availabilityReport("cpu", &report.CPUData{PSISome10: 10, PSIAvailable: &available}), wantValue: 10},
		{name: "legacy fixture", metric: "cpu_psi_pressure", report: availabilityReport("cpu", &report.CPUData{PSISome10: 10}), wantValue: 10},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, threshold := range DefaultThresholds() {
				if threshold.Metric != tt.metric {
					continue
				}
				value, ok := threshold.Evaluator(tt.report)
				if tt.wantValue == 0 && ok {
					t.Fatalf("unavailable source evaluated as measured: value=%v", value)
				}
				if tt.wantValue > 0 && (!ok || value != tt.wantValue) {
					t.Fatalf("evaluation = %v, %v; want %v", value, ok, tt.wantValue)
				}
			}
		})
	}
}
