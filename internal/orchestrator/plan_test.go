package orchestrator

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/snmp161/melisa/internal/collector"
	"github.com/snmp161/melisa/internal/report"
)

func TestPreviewQuickArgumentsAndDuration(t *testing.T) {
	plan, err := Preview(context.Background(), Options{Profile: "quick", Duration: "2s", MaxParallel: 1, ProcRoot: "../../testdata/proc", SysRoot: "../../testdata/sys"})
	if err != nil {
		t.Fatalf("Preview: %v", err)
	}
	if plan.ExpectedDuration != "2s" || plan.MaxParallel != 1 {
		t.Fatalf("plan = %+v", plan)
	}
	found := false
	for _, item := range plan.Collectors {
		if item.Name == "opensnoop" {
			found = true
			if !slices.Equal(item.Args, []string{"-d", "2"}) {
				t.Fatalf("opensnoop args = %v", item.Args)
			}
		}
	}
	if !found {
		t.Fatal("opensnoop is missing from quick plan")
	}
	for i := 1; i < len(plan.Collectors); i++ {
		if plan.Collectors[i-1].Name > plan.Collectors[i].Name {
			t.Fatalf("collectors are not sorted: %v", plan.Collectors)
		}
	}
}

func TestPreviewDoesNotCollectInjectedCollectors(t *testing.T) {
	injected := &mockCollector{name: "injected", category: "cpu", tier: 1, data: &report.CPUData{}}
	plan, err := Preview(context.Background(), Options{Profile: "quick", Duration: "2s", Collectors: []collector.Collector{injected}})
	if err != nil {
		t.Fatalf("Preview: %v", err)
	}
	if injected.collectCalled {
		t.Fatal("injected collector ran during preview")
	}
	if len(plan.Collectors) != 1 || !plan.Collectors[0].Run {
		t.Fatalf("injected plan = %+v", plan.Collectors)
	}
}

func TestPreviewDeepIncludesExpensiveTools(t *testing.T) {
	plan, err := Preview(context.Background(), Options{Profile: "deep", Duration: "2s", ProcRoot: "../../testdata/proc", SysRoot: "../../testdata/sys"})
	if err != nil {
		t.Fatalf("Preview: %v", err)
	}
	found := false
	for _, item := range plan.Collectors {
		if item.Name == "memleak" {
			found = true
			if item.CostClass != "expensive" || !slices.Equal(item.Args, []string{"-a", "2"}) {
				t.Fatalf("memleak plan = %+v", item)
			}
		}
	}
	if !found {
		t.Fatal("deep plan does not include memleak")
	}
}

func TestPreviewRecordsHostPressure(t *testing.T) {
	root := t.TempDir()
	writePlanFixture(t, root, "meminfo", "MemTotal: 1024 kB\nMemAvailable: 1 kB\n")
	writePlanFixture(t, root, "loadavg", "0.0 0.0 0.0\n")
	writePlanFixture(t, root, "pressure/cpu", "some avg10=0.00 avg60=0.00\nfull avg10=0.00 avg60=0.00\n")
	injected := &mockCollector{name: "memleak", category: "memory", tier: 2, data: &report.MemoryData{}}
	plan, err := Preview(context.Background(), Options{Profile: "deep", ProcRoot: root, Collectors: []collector.Collector{injected}})
	if err != nil {
		t.Fatalf("Preview: %v", err)
	}
	if len(plan.Collectors) != 1 || plan.Collectors[0].Run || !strings.Contains(plan.Collectors[0].Reason, "host pressure") {
		t.Fatalf("pressure plan = %+v", plan.Collectors)
	}
}

func writePlanFixture(t *testing.T, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
