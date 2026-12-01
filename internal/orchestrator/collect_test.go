package orchestrator

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/snmp161/melisa/internal/collector"
	"github.com/snmp161/melisa/internal/report"
)

func TestCollectWithInjectedCollectors(t *testing.T) {
	mock := &mockCollector{name: "cpu_utilization", category: "cpu", tier: 1, data: &report.CPUData{}}
	reportData, err := Collect(context.Background(), Options{
		Profile:    "quick",
		Focus:      "network,disk",
		Duration:   "2s",
		Version:    "test",
		AIPrompt:   true,
		Collectors: []collector.Collector{mock},
	})
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if mock.receivedConfig.Duration != 2*time.Second {
		t.Errorf("collector duration = %v, want 2s", mock.receivedConfig.Duration)
	}
	if !slices.Equal(mock.receivedConfig.Focus, []string{"network", "disk"}) {
		t.Errorf("focus = %v", mock.receivedConfig.Focus)
	}
	if reportData.Metadata.Duration != "2s" || reportData.Metadata.Version != "test" {
		t.Errorf("metadata = %+v", reportData.Metadata)
	}
	if reportData.AIContext == nil {
		t.Fatal("AI prompt was not attached")
	}
}

func TestCollectRejectsEmptyInjectedCollectorSet(t *testing.T) {
	_, err := Collect(context.Background(), Options{Profile: "quick", Collectors: []collector.Collector{}})
	if err == nil {
		t.Fatal("empty collector set was accepted")
	}
}
