package collector

import (
	"context"
	"github.com/snmp161/melisa/internal/report"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPSIParserAvailability(t *testing.T) {
	root := t.TempDir()
	writeCollectorFixture(t, root, "pressure/cpu", "some avg10=0.00 avg60=1.50\nfull avg10=0.00 avg60=0.00\n")
	cpuData := &report.CPUData{}
	if err := newCPUCollector(root).parseCPUPSI(cpuData); err != nil {
		t.Fatalf("valid PSI: %v", err)
	}
	if cpuData.PSIAvailable == nil || !*cpuData.PSIAvailable {
		t.Fatal("valid PSI is not marked available")
	}

	missingData := &report.CPUData{}
	if err := newCPUCollector(t.TempDir()).parseCPUPSI(missingData); err == nil {
		t.Fatal("missing PSI was accepted")
	}
	if missingData.PSIAvailable == nil || *missingData.PSIAvailable {
		t.Fatal("missing PSI is not marked unavailable")
	}

	malformedRoot := t.TempDir()
	writeCollectorFixture(t, malformedRoot, "pressure/cpu", "some avg10=not-a-number\n")
	malformedData := &report.CPUData{}
	if err := newCPUCollector(malformedRoot).parseCPUPSI(malformedData); err == nil {
		t.Fatal("malformed PSI was accepted")
	}
	if malformedData.PSIAvailable == nil || *malformedData.PSIAvailable {
		t.Fatal("malformed PSI is not marked unavailable")
	}
}

func TestNetworkCollectorReportsUnavailableConntrack(t *testing.T) {
	procRoot := t.TempDir()
	writeCollectorFixture(t, procRoot, "net/dev", "Inter-| Receive | Transmit\n face |bytes packets errs drop fifo frame compressed multicast|bytes packets errs drop fifo colls carrier compressed\n lo: 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0\n")
	collector := NewNetworkCollector(procRoot, t.TempDir(), &mockCommandRunner{})
	cfg := DefaultConfig()
	cfg.SampleInterval = time.Millisecond
	result, err := collector.Collect(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	joined := strings.Join(result.Errors, "\n")
	if !strings.Contains(joined, "not_present") || !strings.Contains(joined, "nf_conntrack_max") {
		t.Fatalf("conntrack availability errors = %v", result.Errors)
	}
}

func TestPSIParserPermissionDenied(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permission-denied fixture requires non-root")
	}
	root := t.TempDir()
	writeCollectorFixture(t, root, "pressure/cpu", "some avg10=0.00\n")
	if err := os.Chmod(filepath.Join(root, "pressure", "cpu"), 0o000); err != nil {
		t.Fatalf("chmod PSI: %v", err)
	}
	data := &report.CPUData{}
	if err := newCPUCollector(root).parseCPUPSI(data); err == nil {
		t.Fatal("protected PSI was accepted")
	}
	if data.PSIAvailable == nil || *data.PSIAvailable {
		t.Fatal("protected PSI is not marked unavailable")
	}
}

func TestCPUCollectorReportsOptionalSourceErrors(t *testing.T) {
	procRoot := t.TempDir()
	writeCollectorFixture(t, procRoot, "stat", "cpu 100 0 100 100 0 0 0 0 0 0\ncpu0 100 0 100 100 0 0 0 0 0 0\nctxt 1000\n")
	writeCollectorFixture(t, procRoot, "loadavg", "1.0 0.5 0.2\n")
	writeCollectorFixture(t, procRoot, "pressure/cpu", "some avg10=0.00 avg60=0.00\n")
	updateDone := make(chan error, 1)
	time.AfterFunc(20*time.Millisecond, func() {
		updateDone <- os.WriteFile(filepath.Join(procRoot, "stat"), []byte("cpu 200 0 200 200 0 0 0 0 0 0\ncpu0 200 0 200 200 0 0 0 0 0 0\nctxt 2000\n"), 0o600)
	})
	cfg := DefaultConfig()
	cfg.SampleInterval = 100 * time.Millisecond
	result, err := newCPUCollector(procRoot).Collect(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if err := <-updateDone; err != nil {
		t.Fatalf("update stat: %v", err)
	}
	joined := strings.Join(result.Errors, "\n")
	if !strings.Contains(joined, "sched_latency_ns") || !strings.Contains(joined, "not_present") {
		t.Fatalf("scheduler availability errors = %v", result.Errors)
	}
	if strings.Contains(joined, "pressure/cpu") {
		t.Fatalf("valid PSI was reported unavailable: %v", result.Errors)
	}
}
