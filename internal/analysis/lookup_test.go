package analysis

import (
	"github.com/snmp161/melisa/internal/report"
	"testing"
)

func TestDataOfSkipsOtherPayloadTypes(t *testing.T) {
	cpu := &report.CPUData{NumCPUs: 4}
	reportData := &report.Report{Categories: map[string][]report.Result{
		"cpu": {{Data: &report.MemoryData{}}, {Data: cpu}},
	}}
	got, ok := dataOf[report.CPUData](reportData, "cpu")
	if !ok || got != cpu {
		t.Fatalf("dataOf = %p, %v; want %p, true", got, ok, cpu)
	}
	if _, ok := dataOf[report.DiskData](reportData, "cpu"); ok {
		t.Fatal("dataOf returned a payload of the wrong type")
	}
	if _, ok := dataOf[report.CPUData](nil, "cpu"); ok {
		t.Fatal("dataOf returned data for a nil report")
	}
}

func TestForEachDataVisitsAllMatchingResults(t *testing.T) {
	reportData := &report.Report{Categories: map[string][]report.Result{
		"cpu": {{Data: &report.CPUData{NumCPUs: 2}}, {Data: &report.MemoryData{}}, {Data: &report.CPUData{NumCPUs: 8}}},
	}}
	var total int
	forEachData(reportData, "cpu", func(cpu *report.CPUData) { total += cpu.NumCPUs })
	if total != 10 {
		t.Fatalf("total CPUs = %d, want 10", total)
	}
	forEachData(nil, "cpu", func(*report.CPUData) { t.Fatal("called for nil report") })
}
