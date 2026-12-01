package collector

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/snmp161/melisa/internal/procfs"
	"github.com/snmp161/melisa/internal/report"
)

// testdata layout (relative to this file):
//   ../../testdata/proc/diskstats           — 8 entries: sda, sda1, sda2, nvme0n1, nvme0n1p1, loop0, loop1, dm-0
//   ../../testdata/sys/block/sda/queue/     — scheduler, nr_requests, rotational, read_ahead_kb
//   ../../testdata/sys/block/nvme0n1/queue/ — same four files
//   ../../testdata/proc/pressure/io         — PSI some + full lines

// testProcRoot and testSysRoot are declared in memory_test.go;
// reuse those package-level constants here.

// ---------- 1. isVirtualOrPartition ----------

func TestIsVirtualOrPartition(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantSkip bool // true = should be filtered out
	}{
		// Whole disks -- should pass (return false)
		{"sda whole disk", "sda", false},
		{"sdb whole disk", "sdb", false},
		{"nvme0n1 whole disk", "nvme0n1", false},
		{"nvme1n1 whole disk", "nvme1n1", false},
		{"vda virtio disk", "vda", false},
		{"hda legacy disk", "hda", false},
		{"mmcblk0 mmc disk", "mmcblk0", false},

		// Partitions -- should be skipped (return true)
		{"sda1 partition", "sda1", true},
		{"sda12 partition", "sda12", true},
		{"sdb3 partition", "sdb3", true},
		{"nvme0n1p1 partition", "nvme0n1p1", true},
		{"nvme0n1p15 partition", "nvme0n1p15", true},
		{"nvme2n1p3 partition", "nvme2n1p3", true},
		{"vda1 partition", "vda1", true},
		{"vda15 partition", "vda15", true},
		{"hda1 partition", "hda1", true},
		{"mmcblk0p1 partition", "mmcblk0p1", true},
		{"mmcblk0p5 partition", "mmcblk0p5", true},

		// Virtual devices -- should be skipped (return true)
		{"loop0 device", "loop0", true},
		{"loop1 device", "loop1", true},
		{"loop99 device", "loop99", true},
		{"dm-0 device-mapper", "dm-0", true},
		{"dm-5 device-mapper", "dm-5", true},
		{"ram0 ramdisk", "ram0", true},
		{"ram16 ramdisk", "ram16", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := isVirtualOrPartition(tt.input)
			if got != tt.wantSkip {
				t.Errorf("isVirtualOrPartition(%q) = %v, want %v", tt.input, got, tt.wantSkip)
			}
		})
	}
}

// ---------- 2. readDiskStats ----------

func TestReadDiskStats(t *testing.T) {
	dc := NewDiskCollector(testProcRoot, testSysRoot)
	stats, err := dc.readDiskStats()
	if err != nil {
		t.Fatalf("readDiskStats: %v", err)
	}

	// Should contain only whole disks: sda and nvme0n1.
	// Partitions (sda1, sda2, nvme0n1p1) and virtual devices (loop0, loop1, dm-0)
	// must be filtered out.
	wantDevices := []string{"sda", "nvme0n1"}
	skipDevices := []string{"sda1", "sda2", "nvme0n1p1", "loop0", "loop1", "dm-0"}

	for _, name := range wantDevices {
		if _, ok := stats[name]; !ok {
			t.Errorf("expected device %q in results, but not found", name)
		}
	}
	for _, name := range skipDevices {
		if _, ok := stats[name]; ok {
			t.Errorf("device %q should be filtered out, but found in results", name)
		}
	}

	if len(stats) != 2 {
		t.Errorf("expected 2 devices, got %d", len(stats))
	}

	// Verify sda parsed values from testdata:
	//   8  0 sda 50000 1000 2000000 25000 30000 500 1500000 15000 0 20000 40000
	// fields[3]=readOps=50000, fields[5]=readSectors=2000000, fields[7]=writeOps=30000,
	// fields[9]=writeSectors=1500000, fields[11]=ioInProg=0, fields[12]=ioTimeMs=20000,
	// fields[13]=wIOTimeMs=40000
	sda := stats["sda"]
	if sda.readOps != 50000 {
		t.Errorf("sda readOps = %d, want 50000", sda.readOps)
	}
	if sda.readSectors != 2000000 {
		t.Errorf("sda readSectors = %d, want 2000000", sda.readSectors)
	}
	if sda.writeOps != 30000 {
		t.Errorf("sda writeOps = %d, want 30000", sda.writeOps)
	}
	if sda.writeSectors != 1500000 {
		t.Errorf("sda writeSectors = %d, want 1500000", sda.writeSectors)
	}
	if sda.ioInProg != 0 {
		t.Errorf("sda ioInProg = %d, want 0", sda.ioInProg)
	}
	if sda.ioTimeMs != 20000 {
		t.Errorf("sda ioTimeMs = %d, want 20000", sda.ioTimeMs)
	}
	if sda.wIOTimeMs != 40000 {
		t.Errorf("sda wIOTimeMs = %d, want 40000", sda.wIOTimeMs)
	}
	if sda.readTimeMs != 25000 || sda.writeTimeMs != 15000 {
		t.Errorf("sda ticks = read %d write %d", sda.readTimeMs, sda.writeTimeMs)
	}

	// Verify nvme0n1 parsed values:
	//   259  0 nvme0n1 100000 0 4000000 10000 80000 0 3200000 8000 5 15000 18000
	nvme := stats["nvme0n1"]
	if nvme.readOps != 100000 {
		t.Errorf("nvme0n1 readOps = %d, want 100000", nvme.readOps)
	}
	if nvme.readSectors != 4000000 {
		t.Errorf("nvme0n1 readSectors = %d, want 4000000", nvme.readSectors)
	}
	if nvme.writeOps != 80000 {
		t.Errorf("nvme0n1 writeOps = %d, want 80000", nvme.writeOps)
	}
	if nvme.writeSectors != 3200000 {
		t.Errorf("nvme0n1 writeSectors = %d, want 3200000", nvme.writeSectors)
	}
	if nvme.ioInProg != 5 {
		t.Errorf("nvme0n1 ioInProg = %d, want 5", nvme.ioInProg)
	}
	if nvme.ioTimeMs != 15000 {
		t.Errorf("nvme0n1 ioTimeMs = %d, want 15000", nvme.ioTimeMs)
	}
	if nvme.wIOTimeMs != 18000 {
		t.Errorf("nvme0n1 wIOTimeMs = %d, want 18000", nvme.wIOTimeMs)
	}
	if nvme.readTimeMs != 10000 || nvme.writeTimeMs != 8000 {
		t.Errorf("nvme ticks = read %d write %d", nvme.readTimeMs, nvme.writeTimeMs)
	}
}

func TestReadDiskStats_MissingFile(t *testing.T) {
	dc := NewDiskCollector("/nonexistent/path", testSysRoot)
	if stats, err := dc.readDiskStats(); err == nil {
		t.Errorf("readDiskStats: want error for missing procfs, got %v", stats)
	}
}

func TestReadDiskStats_Unreadable(t *testing.T) {
	root := t.TempDir()
	// A directory in place of the file: opening succeeds, reading fails.
	if err := os.Mkdir(filepath.Join(root, "diskstats"), 0o755); err != nil {
		t.Fatal(err)
	}
	if stats, err := NewDiskCollector(root, testSysRoot).readDiskStats(); err == nil {
		t.Errorf("readDiskStats: want error for unreadable file, got %v", stats)
	}
}

func TestReadDiskStats_NoWholeDisks(t *testing.T) {
	root := t.TempDir()
	// Only a loop device: readable, so an empty result is data, not an error.
	content := "   7       0 loop0 100 0 800 10 0 0 0 0 0 10 10\n"
	if err := os.WriteFile(filepath.Join(root, "diskstats"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	stats, err := NewDiskCollector(root, testSysRoot).readDiskStats()
	if err != nil || len(stats) != 0 {
		t.Errorf("readDiskStats = %v, %v; want empty map and no error", stats, err)
	}
}

func TestDiskCollect_MissingDiskstats(t *testing.T) {
	cfg := CollectConfig{SampleInterval: time.Millisecond}
	result, err := NewDiskCollector(t.TempDir(), testSysRoot).Collect(context.Background(), cfg)
	if err == nil {
		t.Fatalf("Collect: want error without /proc/diskstats, got result %+v", result)
	}
}

func TestReadDiskStats_MalformedLines(t *testing.T) {
	root := t.TempDir()
	diskstats := "   8       0 sda 50000 1000 2000000 25000 30000 500 1500000 15000 0 20000 40000\n" +
		"   8      16 sdb x 0 0 0 0 0 0 0 0 0 0\n" +
		// I/Os in progress is an unsigned int in the kernel.
		"   8      32 sdc 1 0 1 0 1 0 1 0 4294967296 0 0\n" +
		"   8      48 sdd 1 0 1 0 1 0 1 0 0 0 -1\n" +
		// Operation counters are unsigned long.
		"   8      64 sde 18446744073709551616 0 0 0 0 0 0 0 0 0 0\n" +
		"   8      80 sdf 1 2 3\n"
	if err := os.WriteFile(filepath.Join(root, "diskstats"), []byte(diskstats), 0o600); err != nil {
		t.Fatal(err)
	}

	stats, err := NewDiskCollector(root, testSysRoot).readDiskStats()
	if err != nil {
		t.Fatalf("readDiskStats: %v", err)
	}
	if len(stats) != 1 {
		t.Fatalf("got devices %v, want only sda", stats)
	}
	if sda, ok := stats["sda"]; !ok || sda.readOps != 50000 || sda.wIOTimeMs != 40000 {
		t.Errorf("sda = %+v, ok = %v; want readOps 50000 and wIOTimeMs 40000", sda, ok)
	}
}

func TestDiskDelta(t *testing.T) {
	base := diskStatsRaw{
		readOps: 100, readSectors: 1000, writeOps: 50, writeSectors: 400,
		ioTimeMs: 1000, wIOTimeMs: 2000,
	}
	with := func(f func(*diskStatsRaw)) diskStatsRaw {
		s := base
		f(&s)
		return s
	}

	tests := []struct {
		name   string
		s1, s2 diskStatsRaw
		want   report.DiskDevice
		wantOK bool
	}{
		{
			name: "steady increase",
			s1:   base,
			s2: diskStatsRaw{
				readOps: 150, readSectors: 1200, writeOps: 70, writeSectors: 500,
				ioInProg: 3, ioTimeMs: 1500, wIOTimeMs: 2600,
			},
			want: report.DiskDevice{
				Name: "sda", ReadOps: 50, WriteOps: 20, ReadBytes: 200 * 512, WriteBytes: 100 * 512,
				IOInProgress: 3, IOTimeMs: 500, WeightedIOMs: 600,
			},
			wantOK: true,
		},
		{
			// The kernel prints the time fields as unsigned int; weighted
			// time wraps within days on a busy device.
			name:   "time fields wrap at 2^32",
			s1:     with(func(s *diskStatsRaw) { s.ioTimeMs = math.MaxUint32 - 99; s.wIOTimeMs = math.MaxUint32 - 9 }),
			s2:     with(func(s *diskStatsRaw) { s.ioTimeMs = 400; s.wIOTimeMs = 90 }),
			want:   report.DiskDevice{Name: "sda", IOTimeMs: 500, WeightedIOMs: 100},
			wantOK: true,
		},
		{
			name:   "in-flight at unsigned int maximum",
			s1:     base,
			s2:     with(func(s *diskStatsRaw) { s.ioInProg = math.MaxUint32 }),
			want:   report.DiskDevice{Name: "sda", IOInProgress: math.MaxUint32},
			wantOK: true,
		},
		{
			name:   "largest sector increase that fits in int64 bytes",
			s1:     with(func(s *diskStatsRaw) { s.readSectors = 0 }),
			s2:     with(func(s *diskStatsRaw) { s.readSectors = math.MaxInt64 / 512 }),
			want:   report.DiskDevice{Name: "sda", ReadBytes: math.MaxInt64 / 512 * 512},
			wantOK: true,
		},
		{
			name: "read ops reset after device reattachment",
			s1:   base,
			s2:   with(func(s *diskStatsRaw) { s.readOps = 10 }),
		},
		{
			name: "write ops reset",
			s1:   base,
			s2:   with(func(s *diskStatsRaw) { s.writeOps = 0 }),
		},
		{
			name: "read sectors reset",
			s1:   base,
			s2:   with(func(s *diskStatsRaw) { s.readSectors = 999 }),
		},
		{
			name: "write sectors reset",
			s1:   base,
			s2:   with(func(s *diskStatsRaw) { s.writeSectors = 0 }),
		},
		{
			name: "sector increase overflows int64 bytes",
			s1:   with(func(s *diskStatsRaw) { s.writeSectors = 0 }),
			s2:   with(func(s *diskStatsRaw) { s.writeSectors = math.MaxInt64/512 + 1 }),
		},
		{
			name: "op increase exceeds int64",
			s1:   with(func(s *diskStatsRaw) { s.readOps = 0 }),
			s2:   with(func(s *diskStatsRaw) { s.readOps = math.MaxUint64 }),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := diskDelta("sda", tt.s1, tt.s2)
			if ok != tt.wantOK {
				t.Fatalf("ok = %v, want %v (device %+v)", ok, tt.wantOK, got)
			}
			if got != tt.want {
				t.Errorf("diskDelta = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// ---------- 3. AvgLatencyMs computation ----------

func TestAvgLatencyMs(t *testing.T) {
	tests := []struct {
		name string
		s1   diskStatsRaw
		s2   diskStatsRaw
		want float64
	}{
		{name: "mixed read/write load", s2: diskStatsRaw{readOps: 100, writeOps: 50, readTimeMs: 200, writeTimeMs: 100}, want: 2},
		{name: "read only", s2: diskStatsRaw{readOps: 500, readTimeMs: 1000}, want: 2},
		{name: "write only", s2: diskStatsRaw{writeOps: 250, writeTimeMs: 500}, want: 2},
		{name: "high latency", s2: diskStatsRaw{readOps: 10, writeOps: 10, readTimeMs: 1000, writeTimeMs: 1000}, want: 100},
		{name: "fractional latency", s2: diskStatsRaw{readOps: 3, writeOps: 7, readTimeMs: 9, writeTimeMs: 6}, want: 1.5},
		{name: "zero ops", s2: diskStatsRaw{readTimeMs: 200, writeTimeMs: 300}, want: 0},
		{
			name: "tick counters wrap",
			s1:   diskStatsRaw{readOps: 10, writeOps: 10, readTimeMs: math.MaxUint32 - 9, writeTimeMs: math.MaxUint32 - 9},
			s2:   diskStatsRaw{readOps: 20, writeOps: 20, readTimeMs: 10, writeTimeMs: 20}, want: 2.5,
		},
		{
			name: "heavy discard and flush time excluded",
			s1:   diskStatsRaw{readOps: 1000, writeOps: 500, readTimeMs: 2000, writeTimeMs: 1000, wIOTimeMs: 100000},
			s2:   diskStatsRaw{readOps: 1010, writeOps: 510, readTimeMs: 2100, writeTimeMs: 1100, wIOTimeMs: 200000}, want: 10,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := diskLatency(tt.s1, tt.s2); math.Abs(got-tt.want) > 1e-9 {
				t.Errorf("diskLatency = %f, want %f", got, tt.want)
			}
		})
	}
}

// ---------- 4. Sysfs enrichment ----------

func TestSysfsEnrichment(t *testing.T) {
	dc := NewDiskCollector(testProcRoot, testSysRoot)

	// sda: rotational HDD, mq-deadline scheduler, 128 queue depth, 128 KB read-ahead
	t.Run("sda sysfs", func(t *testing.T) {
		basePath := testSysRoot + "/block/sda"

		sched := dc.readScheduler(basePath)
		if sched != "mq-deadline" {
			t.Errorf("sda scheduler = %q, want %q", sched, "mq-deadline")
		}

		qd := dc.readQueueDepth(basePath)
		if qd != 128 {
			t.Errorf("sda queue depth = %d, want 128", qd)
		}

		rot, _ := procfs.ReadFile(basePath + "/queue/rotational")
		if rot != "1" {
			t.Errorf("sda rotational raw = %q, want %q", rot, "1")
		}
		if rot != "1" {
			t.Errorf("sda should be rotational (HDD)")
		}

		raKB, _ := procfs.ReadFile(basePath + "/queue/read_ahead_kb")
		if raKB != "128" {
			t.Errorf("sda read_ahead_kb = %q, want %q", raKB, "128")
		}
	})

	// nvme0n1: non-rotational SSD, "none" scheduler, 256 queue depth, 128 KB read-ahead
	t.Run("nvme0n1 sysfs", func(t *testing.T) {
		basePath := testSysRoot + "/block/nvme0n1"

		sched := dc.readScheduler(basePath)
		if sched != "none" {
			t.Errorf("nvme0n1 scheduler = %q, want %q", sched, "none")
		}

		qd := dc.readQueueDepth(basePath)
		if qd != 256 {
			t.Errorf("nvme0n1 queue depth = %d, want 256", qd)
		}

		rot, _ := procfs.ReadFile(basePath + "/queue/rotational")
		if rot != "0" {
			t.Errorf("nvme0n1 rotational raw = %q, want %q", rot, "0")
		}

		raKB, _ := procfs.ReadFile(basePath + "/queue/read_ahead_kb")
		if raKB != "128" {
			t.Errorf("nvme0n1 read_ahead_kb = %q, want %q", raKB, "128")
		}
	})

	// Missing sysfs path should return zero-value defaults without errors
	t.Run("missing sysfs graceful fallback", func(t *testing.T) {
		basePath := testSysRoot + "/block/nonexistent"

		sched := dc.readScheduler(basePath)
		if sched != "" {
			t.Errorf("missing scheduler = %q, want empty string", sched)
		}

		qd := dc.readQueueDepth(basePath)
		if qd != 0 {
			t.Errorf("missing queue depth = %d, want 0", qd)
		}

		rot, _ := procfs.ReadFile(basePath + "/queue/rotational")
		if rot != "" {
			t.Errorf("missing rotational = %q, want empty string", rot)
		}

		raKB, _ := procfs.ReadFile(basePath + "/queue/read_ahead_kb")
		if raKB != "" {
			t.Errorf("missing read_ahead_kb = %q, want empty string", raKB)
		}
	})
}

// ---------- 5. I/O PSI parsing ----------

func TestParseIOPSI(t *testing.T) {
	t.Run("valid psi file", func(t *testing.T) {
		dc := NewDiskCollector(testProcRoot, testSysRoot)
		data := &report.DiskData{}
		dc.parseIOPSI(data)

		// testdata/proc/pressure/io:
		//   some avg10=3.20 avg60=2.10 avg300=1.05 total=8000000
		//   full avg10=1.50 avg60=0.80 avg300=0.40 total=3000000
		// parseIOPSI only reads the "some" line for avg10 and avg60.
		if math.Abs(data.PSISome10-3.20) > 1e-9 {
			t.Errorf("PSISome10 = %f, want 3.20", data.PSISome10)
		}
		if math.Abs(data.PSISome60-2.10) > 1e-9 {
			t.Errorf("PSISome60 = %f, want 2.10", data.PSISome60)
		}
	})

	t.Run("missing psi file does not panic", func(t *testing.T) {
		dc := NewDiskCollector("/nonexistent/path", testSysRoot)
		data := &report.DiskData{}
		dc.parseIOPSI(data)

		// Values must remain zero when the file is absent
		if data.PSISome10 != 0 {
			t.Errorf("missing PSISome10 = %f, want 0", data.PSISome10)
		}
		if data.PSISome60 != 0 {
			t.Errorf("missing PSISome60 = %f, want 0", data.PSISome60)
		}
	})
}

// ---------- 6. NewDiskCollector + metadata ----------

func TestNewDiskCollector(t *testing.T) {
	dc := NewDiskCollector("/proc", "/sys")

	if dc.procRoot != "/proc" {
		t.Errorf("procRoot = %q, want /proc", dc.procRoot)
	}
	if dc.sysRoot != "/sys" {
		t.Errorf("sysRoot = %q, want /sys", dc.sysRoot)
	}
	if dc.Name() != "disk_stats" {
		t.Errorf("Name() = %q, want disk_stats", dc.Name())
	}
	if dc.Category() != "disk" {
		t.Errorf("Category() = %q, want disk", dc.Category())
	}

	avail := dc.Available()
	if avail.Tier != 1 {
		t.Errorf("Available().Tier = %d, want 1", avail.Tier)
	}
}

func TestDiskCollectorLatencyUsesReadWriteTicks(t *testing.T) {
	procRoot := t.TempDir()
	path := filepath.Join(procRoot, "diskstats")
	first := "8 0 sda 1000 0 0 2000 500 0 0 1000 0 100000 100000 10000 20000 300 400\n"
	second := "8 0 sda 1010 0 0 2100 510 0 0 1100 0 200000 200000 10000 20000 300 400\n"
	if err := os.WriteFile(path, []byte(first), 0o600); err != nil {
		t.Fatalf("write first sample: %v", err)
	}
	updateDone := make(chan error, 1)
	time.AfterFunc(20*time.Millisecond, func() {
		updateDone <- os.WriteFile(path, []byte(second), 0o600)
	})

	cfg := DefaultConfig()
	cfg.SampleInterval = 100 * time.Millisecond
	result, err := NewDiskCollector(procRoot, t.TempDir()).Collect(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if err := <-updateDone; err != nil {
		t.Fatalf("write second sample: %v", err)
	}
	data, ok := result.Data.(*report.DiskData)
	if !ok {
		t.Fatalf("data type = %T", result.Data)
	}
	if len(data.Devices) != 1 {
		t.Fatalf("devices = %+v", data.Devices)
	}
	device := data.Devices[0]
	if math.Abs(device.AvgLatencyMs-10) > 1e-9 {
		t.Errorf("avg latency = %f, want 10ms", device.AvgLatencyMs)
	}
	if device.WeightedIOMs != 100000 {
		t.Errorf("weighted IO = %d, want 100000", device.WeightedIOMs)
	}
}
