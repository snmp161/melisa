package orchestrator

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/snmp161/melisa/internal/collector"
	"github.com/snmp161/melisa/internal/report"
)

func TestProfileCostClasses(t *testing.T) {
	standard := RegisterCollectors(collector.CollectConfig{Profile: "standard", ProcRoot: "../../testdata/proc", SysRoot: "../../testdata/sys"})
	for _, item := range standard {
		if item.Name() == "memleak" || item.Name() == "profile" {
			t.Fatalf("expensive %s was included in standard", item.Name())
		}
	}
	deep := RegisterCollectors(collector.CollectConfig{Profile: "deep", ProcRoot: "../../testdata/proc", SysRoot: "../../testdata/sys"})
	found := false
	for _, item := range deep {
		if item.Name() == "memleak" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("deep profile does not include memleak")
	}
	override := RegisterCollectors(collector.CollectConfig{Profile: "standard", AllowExpensive: true, ProcRoot: "../../testdata/proc", SysRoot: "../../testdata/sys"})
	found = false
	for _, item := range override {
		if item.Name() == "memleak" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("allow-expensive does not include memleak")
	}
}

type concurrentCollector struct {
	name   string
	active *atomic.Int32
	max    *atomic.Int32
}

func (c *concurrentCollector) Name() string            { return c.name }
func (*concurrentCollector) Category() report.Category { return report.CategoryCPU }
func (*concurrentCollector) Available() collector.Availability {
	return collector.Availability{Tier: 2}
}
func (c *concurrentCollector) Collect(context.Context, collector.CollectConfig) (*report.Result, error) {
	active := c.active.Add(1)
	for {
		current := c.max.Load()
		if active <= current || c.max.CompareAndSwap(current, active) {
			break
		}
	}
	time.Sleep(10 * time.Millisecond)
	c.active.Add(-1)
	return &report.Result{Collector: c.name, Category: report.CategoryCPU}, nil
}

func TestMaxParallelLimit(t *testing.T) {
	var active, maximum atomic.Int32
	var collectors []collector.Collector
	for _, name := range []string{"a", "b", "c", "d", "e", "f"} {
		collectors = append(collectors, &concurrentCollector{name: name, active: &active, max: &maximum})
	}
	orchestrator := newNoHostLock(collectors, collector.DefaultConfig())
	results := orchestrator.runCollectorsLimited(context.Background(), collectors, 2)
	if len(results) != 1 || len(results["cpu"]) != len(collectors) {
		t.Fatalf("results = %+v", results)
	}
	if maximum.Load() > 2 {
		t.Fatalf("maximum concurrency = %d, want <= 2", maximum.Load())
	}
}

func TestPreflightSkipsExpensiveWithReason(t *testing.T) {
	collectors := []collector.Collector{
		&mockCollector{name: "memleak", category: "memory", tier: 2, data: &report.MemoryData{}},
		&mockCollector{name: "opensnoop", category: "process", tier: 2, data: &report.ProcessData{}},
	}
	orchestrator := newNoHostLock(collectors, collector.DefaultConfig())
	orchestrator.preflightFn = func() hostPressure { return hostPressure{availableBytes: 1} }
	active, skipped := orchestrator.filterExpensive(collectors)
	if len(active) != 1 || active[0].Name() != "opensnoop" || len(skipped) != 1 {
		t.Fatalf("active = %v, skipped = %v", active, skipped)
	}
	if !strings.Contains(skipped[0].Errors[0], "--allow-expensive") || !strings.Contains(skipped[0].Errors[0], "MemAvailable") {
		t.Fatalf("skip reason = %v", skipped[0].Errors)
	}
	orchestrator.config.AllowExpensive = true
	active, skipped = orchestrator.filterExpensive(collectors)
	if len(active) != 2 || len(skipped) != 0 {
		t.Fatalf("override active = %v, skipped = %v", active, skipped)
	}
}

func TestHostLock(t *testing.T) {
	lock, err := acquireHostLock()
	if err != nil {
		t.Fatalf("first lock: %v", err)
	}
	if _, err := acquireHostLock(); err == nil || !strings.Contains(err.Error(), "another collection is running") {
		t.Fatalf("second lock error = %v", err)
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	lock, err = acquireHostLock()
	if err != nil {
		t.Fatalf("lock after close: %v", err)
	}
	_ = lock.Close()
}

func TestRunReportsLockFailure(t *testing.T) {
	orchestrator := newNoHostLock(nil, collector.DefaultConfig())
	orchestrator.lockFn = func() (collectionLock, error) {
		return nil, errors.New("another collection is running")
	}
	if _, err := orchestrator.Run(context.Background()); err == nil || !strings.Contains(err.Error(), "another collection is running") {
		t.Fatalf("lock error = %v", err)
	}
}

type deadlineCollector struct{}

func (*deadlineCollector) Name() string                      { return "deadline" }
func (*deadlineCollector) Category() report.Category         { return report.CategoryCPU }
func (*deadlineCollector) Available() collector.Availability { return collector.Availability{Tier: 1} }
func (*deadlineCollector) Collect(ctx context.Context, _ collector.CollectConfig) (*report.Result, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestTotalTimeBudget(t *testing.T) {
	cfg := collector.DefaultConfig()
	cfg.TimeBudget = 20 * time.Millisecond
	orchestrator := newNoHostLock([]collector.Collector{&deadlineCollector{}}, cfg)
	start := time.Now()
	reportData, err := orchestrator.Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("time budget was not enforced: %s", elapsed)
	}
	results := reportData.Categories["cpu"]
	if len(results) != 1 || len(results[0].Errors) == 0 || !strings.Contains(results[0].Errors[0], "deadline") {
		t.Fatalf("deadline result = %+v", results)
	}
}
