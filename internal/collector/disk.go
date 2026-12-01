// Disk collector (Tier 1): /proc/diskstats delta sampling,
// sysfs I/O scheduler, queue depth, rotational flag.
package collector

import (
	"bufio"
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/snmp161/melisa/internal/procfs"
	"github.com/snmp161/melisa/internal/report"
)

// partitionRe matches partition suffixes: sda1, nvme0n1p1, etc.
var partitionRe = regexp.MustCompile(`^(sd[a-z]+|hd[a-z]+|vd[a-z]+)\d+$|^(nvme\d+n\d+)p\d+$|^(mmcblk\d+)p\d+$`)

// DiskCollector gathers disk I/O metrics from procfs/sysfs (Tier 1).
type DiskCollector struct {
	procRoot string
	sysRoot  string
}

func NewDiskCollector(procRoot, sysRoot string) *DiskCollector {
	return &DiskCollector{procRoot: procRoot, sysRoot: sysRoot}
}

func (*DiskCollector) Name() string              { return string(report.CollectorDiskStats) }
func (*DiskCollector) Category() report.Category { return report.CategoryDisk }
func (c *DiskCollector) Available() Availability {
	return Availability{Tier: 1}
}

// sectorSize is the unit of the /proc/diskstats sector counters, independent
// of the device's physical sector size.
const sectorSize = 512

// diskStatsRaw holds raw fields from /proc/diskstats.
//
// The kernel prints operation and sector counts as unsigned long, and the
// time fields and in-flight count as unsigned int
// (Documentation/admin-guide/iostats.rst), so the time fields wrap at 2^32.
type diskStatsRaw struct {
	name         string
	readOps      uint64
	readSectors  uint64
	readTimeMs   uint32
	writeOps     uint64
	writeSectors uint64
	writeTimeMs  uint32
	ioInProg     uint32
	ioTimeMs     uint32
	wIOTimeMs    uint32
}

func (c *DiskCollector) Collect(ctx context.Context, cfg CollectConfig) (*report.Result, error) {
	start := time.Now()
	var resultErrors sourceErrors

	// Two-point sampling
	sample1, err := c.readDiskStats()
	if err != nil {
		return nil, err
	}

	interval := cfg.SampleInterval
	if interval == 0 {
		interval = 1 * time.Second
	}
	select {
	case <-time.After(interval):
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	sample2, err := c.readDiskStats()
	if err != nil {
		return nil, err
	}

	// Compute deltas
	data := &report.DiskData{SampleIntervalMs: interval.Milliseconds()}
	for name, s2 := range sample2 {
		s1, ok := sample1[name]
		if !ok {
			continue
		}

		dev, ok := diskDelta(name, s1, s2)
		if !ok {
			continue
		}

		dev.AvgLatencyMs = diskLatency(s1, s2)

		// Enrich with sysfs data
		basePath := filepath.Join(c.sysRoot, "block", name)
		if _, err := os.Stat(basePath); err == nil {
			dev.Scheduler = c.readScheduler(basePath)
			dev.QueueDepth = c.readQueueDepth(basePath)
			rotational, _ := procfs.ReadFile(filepath.Join(basePath, "queue", "rotational"))
			dev.Rotational = rotational == "1"
			readAhead, _ := procfs.ReadFile(filepath.Join(basePath, "queue", "read_ahead_kb"))
			dev.ReadAheadKB, _ = strconv.Atoi(readAhead)
		}

		data.Devices = append(data.Devices, dev)
		data.TotalOps += dev.ReadOps + dev.WriteOps
		data.ReadOps += dev.ReadOps
		data.WriteOps += dev.WriteOps
	}

	// I/O PSI pressure
	resultErrors.add(c.parseIOPSI(data))

	return &report.Result{
		Collector: c.Name(),
		Category:  c.Category(),
		Tier:      1,
		StartTime: start,
		EndTime:   time.Now(),
		Data:      data,
		Errors:    resultErrors,
	}, nil
}

// readDiskStats returns the counters of whole disks from /proc/diskstats.
// A readable file without whole disks yields an empty map, not an error.
func (c *DiskCollector) readDiskStats() (map[string]diskStatsRaw, error) {
	path := filepath.Join(c.procRoot, "diskstats")
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	result := make(map[string]diskStatsRaw)
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		// /proc/diskstats has at least 14 fields
		if len(fields) < 14 {
			continue
		}
		name := fields[2]

		// Skip virtual devices and partitions — only process whole disks
		// (sda, nvme0n1, etc.) to avoid double-counting I/O.
		if isVirtualOrPartition(name) {
			continue
		}
		s, err := parseDiskStatsFields(fields)
		if err != nil {
			continue // malformed or out-of-range line
		}
		result[name] = s
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return result, nil
}

// parseDiskStatsFields parses the counters the collector uses from one
// /proc/diskstats line with at least 14 fields. Values that do not fit the
// kernel's field width are rejected instead of being truncated.
func parseDiskStatsFields(fields []string) (diskStatsRaw, error) {
	if len(fields) < 14 {
		return diskStatsRaw{}, fmt.Errorf("diskstats has %d fields, want at least 14", len(fields))
	}
	s := diskStatsRaw{name: fields[2]}
	for _, f := range []struct {
		idx int
		dst *uint64
	}{{3, &s.readOps}, {5, &s.readSectors}, {7, &s.writeOps}, {9, &s.writeSectors}} {
		v, err := strconv.ParseUint(fields[f.idx], 10, 64)
		if err != nil {
			return diskStatsRaw{}, err
		}
		*f.dst = v
	}
	for _, f := range []struct {
		idx int
		dst *uint32
	}{{6, &s.readTimeMs}, {10, &s.writeTimeMs}, {11, &s.ioInProg}, {12, &s.ioTimeMs}, {13, &s.wIOTimeMs}} {
		v, err := strconv.ParseUint(fields[f.idx], 10, 32)
		if err != nil {
			return diskStatsRaw{}, err
		}
		*f.dst = uint32(v)
	}
	return s, nil
}

// diskLatency computes iostat-compatible await from operation tick deltas.
// The 32-bit tick counters wrap naturally; discard and flush time is excluded.
func diskLatency(s1, s2 diskStatsRaw) float64 {
	if s2.readOps < s1.readOps || s2.writeOps < s1.writeOps {
		return 0
	}
	totalOps := (s2.readOps - s1.readOps) + (s2.writeOps - s1.writeOps)
	if totalOps == 0 {
		return 0
	}
	readTicks := uint64(s2.readTimeMs - s1.readTimeMs)
	writeTicks := uint64(s2.writeTimeMs - s1.writeTimeMs)
	return float64(readTicks+writeTicks) / float64(totalOps)
}

// diskDelta computes per-interval metrics for one device from two samples.
// It returns false when a cumulative counter decreased or the increase does
// not fit the report: the kernel resets the counters on device reattachment
// or reinitialization, and such samples are not comparable.
func diskDelta(name string, s1, s2 diskStatsRaw) (report.DiskDevice, bool) {
	readOps, okReadOps := counterDelta(s1.readOps, s2.readOps)
	writeOps, okWriteOps := counterDelta(s1.writeOps, s2.writeOps)
	readSectors, okReadSectors := counterDelta(s1.readSectors, s2.readSectors)
	writeSectors, okWriteSectors := counterDelta(s1.writeSectors, s2.writeSectors)
	if !okReadOps || !okWriteOps || !okReadSectors || !okWriteSectors ||
		readSectors > math.MaxInt64/sectorSize || writeSectors > math.MaxInt64/sectorSize {
		return report.DiskDevice{}, false
	}
	return report.DiskDevice{
		Name:         name,
		ReadOps:      readOps,
		WriteOps:     writeOps,
		ReadBytes:    readSectors * sectorSize,
		WriteBytes:   writeSectors * sectorSize,
		IOInProgress: int64(s2.ioInProg),
		// The time fields are 32-bit and wrap; unsigned 32-bit subtraction
		// yields the elapsed time across one wrap within the interval.
		IOTimeMs:     int64(s2.ioTimeMs - s1.ioTimeMs),
		WeightedIOMs: int64(s2.wIOTimeMs - s1.wIOTimeMs),
	}, true
}

// counterDelta returns cur-prev for a cumulative counter, or false when the
// counter decreased or the increase does not fit in int64.
func counterDelta(prev, cur uint64) (int64, bool) {
	if cur < prev {
		return 0, false
	}
	d := cur - prev
	if d > math.MaxInt64 {
		return 0, false
	}
	return int64(d), true
}

func (c *DiskCollector) readScheduler(basePath string) string {
	data, _ := procfs.ReadFile(filepath.Join(basePath, "queue", "scheduler"))
	// Format: "[mq-deadline] kyber bfq none" — active in brackets
	if idx := strings.Index(data, "["); idx >= 0 {
		end := strings.Index(data[idx:], "]")
		if end > 0 {
			return data[idx+1 : idx+end]
		}
	}
	return data
}

func (c *DiskCollector) readQueueDepth(basePath string) int {
	value, _ := procfs.ReadFile(filepath.Join(basePath, "queue", "nr_requests"))
	v, _ := strconv.Atoi(value)
	return v
}

// isVirtualOrPartition returns true for devices that should be excluded:
// loop devices, ram disks, device-mapper, and partitions (sda1, nvme0n1p1).
func isVirtualOrPartition(name string) bool {
	if strings.HasPrefix(name, "loop") ||
		strings.HasPrefix(name, "ram") ||
		strings.HasPrefix(name, "dm-") {
		return true
	}
	return partitionRe.MatchString(name)
}
