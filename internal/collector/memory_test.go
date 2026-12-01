package collector

import (
	"context"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/snmp161/melisa/internal/procfs"
	"github.com/snmp161/melisa/internal/report"
)

const (
	testProcRoot = "../../testdata/proc"
	testSysRoot  = "../../testdata/sys"
)

// newTestMemoryCollector creates a MemoryCollector pointed at testdata fixtures.
func newTestMemoryCollector() *MemoryCollector {
	return NewMemoryCollector(testProcRoot, testSysRoot)
}

func TestParseMeminfo(t *testing.T) {
	mc := newTestMemoryCollector()
	data := &report.MemoryData{}
	if err := mc.parseMeminfo(data); err != nil {
		t.Fatalf("parseMeminfo: %v", err)
	}

	tests := []struct {
		name string
		got  int64
		want int64
	}{
		{"TotalBytes", data.TotalBytes, 32768000 * 1024},
		{"FreeBytes", data.FreeBytes, 2048000 * 1024},
		{"AvailableBytes", data.AvailableBytes, 16384000 * 1024},
		{"CachedBytes", data.CachedBytes, 8192000 * 1024},
		{"BuffersBytes", data.BuffersBytes, 1024000 * 1024},
		{"SwapTotalBytes", data.SwapTotalBytes, 4096000 * 1024},
		// SwapUsed = SwapTotal - SwapFree = 4096000 - 3072000 = 1024000 kB
		{"SwapUsedBytes", data.SwapUsedBytes, 1024000 * 1024},
		{"DirtyBytes", data.DirtyBytes, 5120 * 1024},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Errorf("%s = %d, want %d", tt.name, tt.got, tt.want)
			}
		})
	}

	// HugePages fields are not multiplied by 1024 (no " kB" suffix in procfs)
	if data.HugePagesTotal != 64 {
		t.Errorf("HugePagesTotal = %d, want 64", data.HugePagesTotal)
	}
	if data.HugePagesFree != 32 {
		t.Errorf("HugePagesFree = %d, want 32", data.HugePagesFree)
	}
}

func TestParseMeminfoMalformedAndOutOfRange(t *testing.T) {
	root := t.TempDir()
	// math.MaxInt64/1024 = 9007199254740991 kB is the largest value whose
	// byte count fits in int64.
	meminfo := "MemTotal:       16384000 kB\n" +
		"MemFree:        99999999999999999999 kB\n" + // exceeds int64
		"MemAvailable:   9007199254740992 kB\n" + // byte count overflows int64
		"Cached:         -5 kB\n" +
		"Buffers:        9007199254740991 kB\n" +
		"SwapTotal:      2048 kB\n" +
		"SwapFree:       garbage kB\n" +
		"HugePages_Total:   99999999999999999999\n" +
		"HugePages_Free:    16\n"
	if err := os.WriteFile(filepath.Join(root, "meminfo"), []byte(meminfo), 0o600); err != nil {
		t.Fatal(err)
	}

	data := &report.MemoryData{}
	if err := NewMemoryCollector(root, testSysRoot).parseMeminfo(data); err != nil {
		t.Fatalf("parseMeminfo: %v", err)
	}

	tests := []struct {
		name string
		got  int64
		want int64
	}{
		{"TotalBytes", data.TotalBytes, 16384000 * 1024},
		{"FreeBytes", data.FreeBytes, 0},
		{"AvailableBytes", data.AvailableBytes, 0},
		{"CachedBytes", data.CachedBytes, 0},
		{"BuffersBytes", data.BuffersBytes, 9007199254740991 * 1024},
		{"SwapTotalBytes", data.SwapTotalBytes, 2048 * 1024},
		// A malformed SwapFree must not be read as zero free swap.
		{"SwapUsedBytes", data.SwapUsedBytes, 0},
		{"HugePagesTotal", int64(data.HugePagesTotal), 0},
		{"HugePagesFree", int64(data.HugePagesFree), 16},
	}
	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("%s = %d, want %d", tt.name, tt.got, tt.want)
		}
	}
}

func TestParseMeminfoMissingFile(t *testing.T) {
	mc := NewMemoryCollector("/nonexistent/proc", testSysRoot)
	data := &report.MemoryData{}
	if err := mc.parseMeminfo(data); err == nil {
		t.Fatal("parseMeminfo: want error for missing file, got nil")
	}
}

func TestParseMeminfoInvalidSource(t *testing.T) {
	tests := []struct {
		name    string
		content string
		isDir   bool // create meminfo as a directory, so reading it fails
	}{
		{name: "unreadable (directory in place of file)", isDir: true},
		{name: "empty file", content: ""},
		{name: "truncated before MemTotal", content: "MemFree:  1024 kB\n"},
		{name: "malformed MemTotal", content: "MemTotal:  lots kB\nMemFree:  1024 kB\n"},
		{name: "zero MemTotal", content: "MemTotal:  0 kB\nMemFree:  0 kB\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "meminfo")
			var err error
			if tt.isDir {
				err = os.Mkdir(path, 0o755)
			} else {
				err = os.WriteFile(path, []byte(tt.content), 0o600)
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := NewMemoryCollector(root, testSysRoot).parseMeminfo(&report.MemoryData{}); err == nil {
				t.Error("parseMeminfo: want error, got nil")
			}
		})
	}
}

func TestMemoryCollectMissingMeminfo(t *testing.T) {
	cfg := CollectConfig{SampleInterval: time.Millisecond}
	result, err := NewMemoryCollector(t.TempDir(), testSysRoot).Collect(context.Background(), cfg)
	if err == nil {
		t.Fatalf("Collect: want error without /proc/meminfo, got result %+v", result)
	}
}

func TestParseVmstat(t *testing.T) {
	mc := newTestMemoryCollector()
	data := &report.MemoryData{}
	mc.parseVmstatFull(data)

	if data.MinorFaults != 1000000 {
		t.Errorf("MinorFaults = %d, want 1000000", data.MinorFaults)
	}
	if data.MajorFaults != 42 {
		t.Errorf("MajorFaults = %d, want 42", data.MajorFaults)
	}
}

func TestParseVmstatMissingFile(t *testing.T) {
	mc := NewMemoryCollector("/nonexistent/proc", testSysRoot)
	data := &report.MemoryData{}
	mc.parseVmstatFull(data)

	if data.MinorFaults != 0 {
		t.Errorf("MinorFaults = %d, want 0 for missing file", data.MinorFaults)
	}
	if data.MajorFaults != 0 {
		t.Errorf("MajorFaults = %d, want 0 for missing file", data.MajorFaults)
	}
}

func TestParsePSI(t *testing.T) {
	mc := newTestMemoryCollector()
	data := &report.MemoryData{}
	mc.parsePSI(data)

	const epsilon = 0.001

	tests := []struct {
		name string
		got  float64
		want float64
	}{
		{"PSISome10", data.PSISome10, 0.50},
		{"PSISome60", data.PSISome60, 0.30},
		{"PSIFull10", data.PSIFull10, 0.10},
		{"PSIFull60", data.PSIFull60, 0.05},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if math.Abs(tt.got-tt.want) > epsilon {
				t.Errorf("%s = %f, want %f", tt.name, tt.got, tt.want)
			}
		})
	}
}

func TestParsePSIMissingFile(t *testing.T) {
	mc := NewMemoryCollector("/nonexistent/proc", testSysRoot)
	data := &report.MemoryData{}
	mc.parsePSI(data)

	// All PSI fields should be zero when pressure file is missing (kernel < 4.20).
	if data.PSISome10 != 0 || data.PSISome60 != 0 {
		t.Errorf("PSI some should be 0 when file missing, got some10=%f some60=%f",
			data.PSISome10, data.PSISome60)
	}
	if data.PSIFull10 != 0 || data.PSIFull60 != 0 {
		t.Errorf("PSI full should be 0 when file missing, got full10=%f full60=%f",
			data.PSIFull10, data.PSIFull60)
	}
}

func TestReadTHPEnabled(t *testing.T) {
	mc := newTestMemoryCollector()
	got := mc.readTHPEnabled()

	// testdata contains "always [madvise] never" — active setting is in brackets.
	if got != "madvise" {
		t.Errorf("readTHPEnabled() = %q, want %q", got, "madvise")
	}
}

func TestReadTHPEnabledMissingFile(t *testing.T) {
	mc := NewMemoryCollector(testProcRoot, "/nonexistent/sys")
	got := mc.readTHPEnabled()

	if got != "" {
		t.Errorf("readTHPEnabled() = %q, want empty string for missing file", got)
	}
}

func TestReadTHPEnabledNoBrackets(t *testing.T) {
	// Create a temp sysfs tree with a THP file that has no brackets.
	tmpDir := t.TempDir()
	thpDir := filepath.Join(tmpDir, "kernel", "mm", "transparent_hugepage")
	if err := os.MkdirAll(thpDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(thpDir, "enabled"), []byte("always\n"), 0644); err != nil {
		t.Fatal(err)
	}

	mc := NewMemoryCollector(testProcRoot, tmpDir)
	got := mc.readTHPEnabled()

	if got != "always" {
		t.Errorf("readTHPEnabled() = %q, want %q for no-bracket input", got, "always")
	}
}

func TestSysctlValues(t *testing.T) {
	mc := newTestMemoryCollector()
	data := &report.MemoryData{}

	// Collect calls the sysctl reading; exercise them directly the same way Collect does.
	data.Swappiness, _ = procfs.ReadSysctlInt(mc.procRoot, "sys/vm/swappiness")
	data.OvercommitMemory, _ = procfs.ReadSysctlInt(mc.procRoot, "sys/vm/overcommit_memory")
	data.OvercommitRatio, _ = procfs.ReadSysctlInt(mc.procRoot, "sys/vm/overcommit_ratio")
	data.DirtyRatio, _ = procfs.ReadSysctlInt(mc.procRoot, "sys/vm/dirty_ratio")
	data.DirtyBackgroundRatio, _ = procfs.ReadSysctlInt(mc.procRoot, "sys/vm/dirty_background_ratio")
	data.MinFreeKbytes, _ = procfs.ReadSysctlInt(mc.procRoot, "sys/vm/min_free_kbytes")

	tests := []struct {
		name string
		got  int
		want int
	}{
		{"Swappiness", data.Swappiness, 60},
		{"OvercommitMemory", data.OvercommitMemory, 0},
		{"OvercommitRatio", data.OvercommitRatio, 50},
		{"DirtyRatio", data.DirtyRatio, 20},
		{"DirtyBackgroundRatio", data.DirtyBackgroundRatio, 10},
		{"MinFreeKbytes", data.MinFreeKbytes, 67584},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Errorf("%s = %d, want %d", tt.name, tt.got, tt.want)
			}
		})
	}
}

func TestSysctlMissingFile(t *testing.T) {
	got, err := procfs.ReadSysctlInt("/nonexistent/proc", "sys/vm/swappiness")
	if err == nil {
		t.Fatal("missing sysctl did not return an error")
	}
	if got != 0 {
		t.Errorf("readSysctlInt for missing file = %d, want 0", got)
	}
}

func TestCollectIntegration(t *testing.T) {
	mc := newTestMemoryCollector()
	cfg := CollectConfig{
		Profile:  "quick",
		ProcRoot: testProcRoot,
		SysRoot:  testSysRoot,
	}

	result, err := mc.Collect(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Collect() error = %v", err)
	}

	// Check Result metadata.
	if result.Collector != "memory_info" {
		t.Errorf("Collector = %q, want %q", result.Collector, "memory_info")
	}
	if result.Category != "memory" {
		t.Errorf("Category = %q, want %q", result.Category, "memory")
	}
	if result.Tier != 1 {
		t.Errorf("Tier = %d, want 1", result.Tier)
	}
	if result.StartTime.IsZero() || result.EndTime.IsZero() {
		t.Error("StartTime or EndTime is zero")
	}
	if result.EndTime.Before(result.StartTime) {
		t.Errorf("EndTime %v is before StartTime %v", result.EndTime, result.StartTime)
	}

	// Verify Data is MemoryData with expected values.
	data, ok := result.Data.(*report.MemoryData)
	if !ok {
		t.Fatalf("Data type = %T, want *model.MemoryData", result.Data)
	}

	// Spot-check a representative subset of fields from each parser.
	if data.TotalBytes != 32768000*1024 {
		t.Errorf("TotalBytes = %d, want %d", data.TotalBytes, 32768000*1024)
	}
	if data.MinorFaults != 1000000 {
		t.Errorf("MinorFaults = %d, want 1000000", data.MinorFaults)
	}
	if data.MajorFaults != 42 {
		t.Errorf("MajorFaults = %d, want 42", data.MajorFaults)
	}
	if data.Swappiness != 60 {
		t.Errorf("Swappiness = %d, want 60", data.Swappiness)
	}
	if data.MinFreeKbytes != 67584 {
		t.Errorf("MinFreeKbytes = %d, want 67584", data.MinFreeKbytes)
	}
	if data.THPEnabled != "madvise" {
		t.Errorf("THPEnabled = %q, want %q", data.THPEnabled, "madvise")
	}

	const epsilon = 0.001
	if math.Abs(data.PSISome10-0.50) > epsilon {
		t.Errorf("PSISome10 = %f, want 0.50", data.PSISome10)
	}
	if math.Abs(data.PSIFull10-0.10) > epsilon {
		t.Errorf("PSIFull10 = %f, want 0.10", data.PSIFull10)
	}

	// SwapUsed should be computed correctly.
	wantSwapUsed := int64(1024000 * 1024)
	if data.SwapUsedBytes != wantSwapUsed {
		t.Errorf("SwapUsedBytes = %d, want %d", data.SwapUsedBytes, wantSwapUsed)
	}

	// HugePages should carry through.
	if data.HugePagesTotal != 64 {
		t.Errorf("HugePagesTotal = %d, want 64", data.HugePagesTotal)
	}
	if data.HugePagesFree != 32 {
		t.Errorf("HugePagesFree = %d, want 32", data.HugePagesFree)
	}
}

func TestMemoryCollectorMetadata(t *testing.T) {
	mc := newTestMemoryCollector()

	if mc.Name() != "memory_info" {
		t.Errorf("Name() = %q, want %q", mc.Name(), "memory_info")
	}
	if mc.Category() != "memory" {
		t.Errorf("Category() = %q, want %q", mc.Category(), "memory")
	}

	avail := mc.Available()
	if avail.Tier != 1 {
		t.Errorf("Available().Tier = %d, want 1", avail.Tier)
	}
}

// ---------- Reclaim/Compaction/THP from vmstat ----------

func TestParseVmstatReclaim(t *testing.T) {
	c := NewMemoryCollector("../../testdata/proc", "../../testdata/sys")
	data := &report.MemoryData{}
	c.parseVmstatFull(data)

	if data.Reclaim == nil {
		t.Fatal("Reclaim is nil")
	}
	r := data.Reclaim
	if r.PgscanDirect != 500 {
		t.Errorf("PgscanDirect = %d, want 500", r.PgscanDirect)
	}
	if r.PgscanKswapd != 15000 {
		t.Errorf("PgscanKswapd = %d, want 15000", r.PgscanKswapd)
	}
	if r.PgstealDirect != 450 {
		t.Errorf("PgstealDirect = %d, want 450", r.PgstealDirect)
	}
	if r.AllocstallNormal != 100 {
		t.Errorf("AllocstallNormal = %d, want 100", r.AllocstallNormal)
	}
	if r.CompactStall != 80 {
		t.Errorf("CompactStall = %d, want 80", r.CompactStall)
	}
	if r.CompactSuccess != 60 {
		t.Errorf("CompactSuccess = %d, want 60", r.CompactSuccess)
	}
	if r.CompactFail != 20 {
		t.Errorf("CompactFail = %d, want 20", r.CompactFail)
	}
	if r.THPFaultAlloc != 5000 {
		t.Errorf("THPFaultAlloc = %d, want 5000", r.THPFaultAlloc)
	}
	if r.THPSplitPage != 150 {
		t.Errorf("THPSplitPage = %d, want 150", r.THPSplitPage)
	}
}

func TestParseVmstatRaw(t *testing.T) {
	c := NewMemoryCollector("../../testdata/proc", "../../testdata/sys")
	raw := c.parseVmstatRaw()
	if raw == nil {
		t.Fatal("parseVmstatRaw returned nil")
	}
	if raw["pgscan_direct"] != 500 {
		t.Errorf("pgscan_direct = %d, want 500", raw["pgscan_direct"])
	}
	if raw["compact_stall"] != 80 {
		t.Errorf("compact_stall = %d, want 80", raw["compact_stall"])
	}
}

func TestComputeReclaimRates(t *testing.T) {
	c := NewMemoryCollector("../../testdata/proc", "../../testdata/sys")
	data := &report.MemoryData{Reclaim: &report.ReclaimStats{}}
	v1 := map[string]int64{"pgscan_direct": 100, "compact_stall": 10, "thp_split_page": 5}
	v2 := map[string]int64{"pgscan_direct": 200, "compact_stall": 30, "thp_split_page": 15}
	c.computeReclaimRates(data, v1, v2, 1.0)

	if data.Reclaim.DirectReclaimRate != 100 {
		t.Errorf("DirectReclaimRate = %f, want 100", data.Reclaim.DirectReclaimRate)
	}
	if data.Reclaim.CompactStallRate != 20 {
		t.Errorf("CompactStallRate = %f, want 20", data.Reclaim.CompactStallRate)
	}
	if data.Reclaim.THPSplitRate != 10 {
		t.Errorf("THPSplitRate = %f, want 10", data.Reclaim.THPSplitRate)
	}
}

func TestComputeReclaimRatesNilSafe(t *testing.T) {
	c := NewMemoryCollector("../../testdata/proc", "../../testdata/sys")
	// Should not panic with nil inputs
	c.computeReclaimRates(nil, nil, nil, 0)
	data := &report.MemoryData{}
	c.computeReclaimRates(data, nil, nil, 1.0)
}

// ---------- GPU/PCIe Collector ----------

// notFoundRunner fails every command the way os/exec does for a missing binary.
type notFoundRunner struct{}

func (notFoundRunner) Run(_ context.Context, name string, _ ...string) ([]byte, error) {
	return nil, &exec.Error{Name: name, Err: exec.ErrNotFound}
}

func TestGPUCollectorNoGPU(t *testing.T) {
	c := &GPUCollector{sysRoot: "/nonexistent", cmdRun: notFoundRunner{}}
	result, err := c.Collect(context.Background(), CollectConfig{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// No nvidia-smi and no NIC: the collector still reports an empty
	// topology instead of disappearing from the report.
	if result == nil {
		t.Fatal("expected a result when no GPU/NIC is detected, got nil")
	}
	topo, ok := result.Data.(*report.PCIeTopology)
	if !ok {
		t.Fatalf("data is not *PCIeTopology: %T", result.Data)
	}
	if len(topo.GPUs) != 0 || len(topo.NICNUMAMap) != 0 || len(topo.CrossNUMAPairs) != 0 {
		t.Errorf("expected empty topology, got %+v", topo)
	}
	if len(result.Errors) != 0 {
		t.Errorf("a missing nvidia-smi is not an error, got %v", result.Errors)
	}
}

func TestGPUCollectorNvidiaSmiFails(t *testing.T) {
	// nvidia-smi is installed but fails, for example on a driver problem.
	mock := &mockCommandRunner{outputs: map[string][]byte{}, errors: map[string]error{}}
	c := &GPUCollector{sysRoot: "/nonexistent", cmdRun: mock}
	result, err := c.Collect(context.Background(), CollectConfig{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil || len(result.Errors) != 1 || !strings.Contains(result.Errors[0], "nvidia-smi") {
		t.Fatalf("expected one nvidia-smi error in the result, got %+v", result)
	}
}

func TestGPUCollectorWithNvidiaGPU(t *testing.T) {
	sysDir := t.TempDir()

	// Create fake NIC with numa_node
	nicDir := filepath.Join(sysDir, "class", "net", "eth0", "device")
	if err := os.MkdirAll(nicDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nicDir, "numa_node"), []byte("0\n"), 0644); err != nil {
		t.Fatal(err)
	}

	mock := &mockCommandRunner{
		outputs: map[string][]byte{
			"nvidia-smi --query-gpu=index,name,driver_version,pci.bus_id,memory.total,memory.used,utilization.gpu,utilization.memory,temperature.gpu,power.draw --format=csv,noheader,nounits": []byte("0, NVIDIA A100-SXM4-80GB, 535.129.03, 00000000:07:00.0, 81920, 45000, 85, 60, 72, 300\n"),
		},
		errors: map[string]error{},
	}

	// Create fake GPU numa_node in sysfs
	gpuPCIDir := filepath.Join(sysDir, "bus", "pci", "devices", "00000000:07:00.0")
	if err := os.MkdirAll(gpuPCIDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gpuPCIDir, "numa_node"), []byte("1\n"), 0644); err != nil {
		t.Fatal(err)
	}

	c := &GPUCollector{sysRoot: sysDir, cmdRun: mock}
	result, err := c.Collect(context.Background(), CollectConfig{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result with GPU detected")
	}

	topo, ok := result.Data.(*report.PCIeTopology)
	if !ok {
		t.Fatalf("data is not *PCIeTopology: %T", result.Data)
	}

	// GPU
	if len(topo.GPUs) != 1 {
		t.Fatalf("GPUs count = %d, want 1", len(topo.GPUs))
	}
	gpu := topo.GPUs[0]
	if gpu.Name != "NVIDIA A100-SXM4-80GB" {
		t.Errorf("GPU name = %q", gpu.Name)
	}
	if gpu.NUMANode != 1 {
		t.Errorf("GPU NUMA = %d, want 1", gpu.NUMANode)
	}
	if gpu.MemoryTotal != 81920 {
		t.Errorf("GPU MemoryTotal = %d, want 81920", gpu.MemoryTotal)
	}
	if gpu.UtilGPU != 85 {
		t.Errorf("GPU UtilGPU = %d, want 85", gpu.UtilGPU)
	}

	// NIC
	if topo.NICNUMAMap["eth0"] != 0 {
		t.Errorf("NIC NUMA = %d, want 0", topo.NICNUMAMap["eth0"])
	}

	// Cross-NUMA: GPU on node 1, NIC on node 0
	if len(topo.CrossNUMAPairs) != 1 {
		t.Fatalf("CrossNUMAPairs = %d, want 1", len(topo.CrossNUMAPairs))
	}
	pair := topo.CrossNUMAPairs[0]
	if pair.GPUNode != 1 || pair.NICNode != 0 {
		t.Errorf("cross-NUMA pair: GPU node=%d, NIC node=%d", pair.GPUNode, pair.NICNode)
	}
}

// ---------- NUMA miss ratio ----------

func TestNUMAMissRatio(t *testing.T) {
	c := NewMemoryCollector("../../testdata/proc", "../../testdata/sys")
	nodes := c.parseNUMAStats()
	// testdata may not have NUMA nodes — just verify no panic
	for _, n := range nodes {
		if n.NumaHit+n.NumaMiss > 0 {
			expectedRatio := float64(n.NumaMiss) / float64(n.NumaHit+n.NumaMiss) * 100
			if math.Abs(n.MissRatio-expectedRatio) > 0.01 {
				t.Errorf("node%d: MissRatio=%.2f, want %.2f", n.Node, n.MissRatio, expectedRatio)
			}
		}
	}
}
