package collector

import (
	"github.com/snmp161/melisa/internal/report"
	"os"
	"path/filepath"
	"testing"
)

func TestParseVmstatSumsAllAllocstallZones(t *testing.T) {
	root := t.TempDir()
	content := "allocstall_normal 1\nallocstall_dma 2\nallocstall_movable 3\nallocstall_dma32 4\nallocstall_device 5\n"
	if err := os.WriteFile(filepath.Join(root, "vmstat"), []byte(content), 0o600); err != nil {
		t.Fatalf("write vmstat: %v", err)
	}
	collector := NewMemoryCollector(root, t.TempDir())
	data := &report.MemoryData{}
	raw := collector.parseVmstatFull(data)
	if data.Reclaim.AllocstallNormal != 1 || data.Reclaim.AllocstallDMA != 2 || data.Reclaim.AllocstallMovable != 3 {
		t.Fatalf("zone counters = %+v", data.Reclaim)
	}
	if data.Reclaim.AllocstallTotal != 15 || raw["allocstall_total"] != 15 {
		t.Fatalf("allocstall total = %d, raw = %d", data.Reclaim.AllocstallTotal, raw["allocstall_total"])
	}
	if got := collector.parseVmstatRaw()["allocstall_total"]; got != 15 {
		t.Fatalf("first sample total = %d", got)
	}
}
