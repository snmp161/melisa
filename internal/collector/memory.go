// Memory collector (Tier 1): /proc/meminfo, vmstat, buddyinfo, PSI,
// swap, NUMA stats, sysctl vm.* parameters.
package collector

import (
	"bufio"
	"context"
	"fmt"
	"github.com/snmp161/melisa/internal/report"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// MemoryCollector gathers memory metrics from procfs (Tier 1).
type MemoryCollector struct {
	procRoot string
	sysRoot  string
}

func NewMemoryCollector(procRoot, sysRoot string) *MemoryCollector {
	return &MemoryCollector{procRoot: procRoot, sysRoot: sysRoot}
}

func (*MemoryCollector) Name() string              { return string(report.CollectorMemoryInfo) }
func (*MemoryCollector) Category() report.Category { return report.CategoryMemory }
func (c *MemoryCollector) Available() Availability {
	return Availability{Tier: 1}
}

func (c *MemoryCollector) Collect(ctx context.Context, cfg CollectConfig) (*report.Result, error) {
	start := time.Now()
	data := &report.MemoryData{}
	var resultErrors sourceErrors

	// /proc/meminfo
	if err := c.parseMeminfo(data); err != nil {
		return nil, err
	}

	// /proc/vmstat — two-point sampling for rate computation
	vmstat1 := c.parseVmstatRaw()
	interval := cfg.SampleInterval
	if interval == 0 {
		interval = 1 * time.Second
	}
	select {
	case <-time.After(interval):
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	vmstat2 := c.parseVmstatFull(data)
	c.computeReclaimRates(data, vmstat1, vmstat2, interval.Seconds())

	// vm.* sysctl settings
	setSysctlInt(c.procRoot, "sys/vm/swappiness", &data.Swappiness, &resultErrors)
	setSysctlInt(c.procRoot, "sys/vm/overcommit_memory", &data.OvercommitMemory, &resultErrors)
	setSysctlInt(c.procRoot, "sys/vm/overcommit_ratio", &data.OvercommitRatio, &resultErrors)
	setSysctlInt(c.procRoot, "sys/vm/dirty_ratio", &data.DirtyRatio, &resultErrors)
	setSysctlInt(c.procRoot, "sys/vm/dirty_background_ratio", &data.DirtyBackgroundRatio, &resultErrors)

	// min_free_kbytes
	setSysctlInt(c.procRoot, "sys/vm/min_free_kbytes", &data.MinFreeKbytes, &resultErrors)

	// Transparent Huge Pages
	data.THPEnabled = c.readTHPEnabled()
	data.THPDefrag = c.readTHPDefrag()

	// Additional vm.* sysctls
	setSysctlInt(c.procRoot, "sys/vm/watermark_scale_factor", &data.WatermarkScaleFactor, &resultErrors)
	setSysctlInt(c.procRoot, "sys/vm/dirty_expire_centisecs", &data.DirtyExpireCentisecs, &resultErrors)
	setSysctlInt(c.procRoot, "sys/vm/dirty_writeback_centisecs", &data.DirtyWritebackCentisecs, &resultErrors)
	setSysctlInt(c.procRoot, "sys/vm/zone_reclaim_mode", &data.ZoneReclaimMode, &resultErrors)
	setSysctlInt(c.procRoot, "sys/kernel/sched_numa_balancing", &data.SchedNumaBalancing, &resultErrors)

	// PSI memory pressure
	resultErrors.add(c.parsePSI(data))

	// /proc/buddyinfo
	data.BuddyInfo = c.parseBuddyinfo()

	// NUMA stats (with distance matrix and CPU list)
	data.NUMANodes = c.parseNUMAStats()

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

// parseMeminfo fills data from /proc/meminfo. It returns an error when the
// file cannot be read or has no valid MemTotal, since every memory metric
// is relative to it.
func (c *MemoryCollector) parseMeminfo(data *report.MemoryData) error {
	path := filepath.Join(c.procRoot, "meminfo")
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		valStr := strings.TrimSpace(parts[1])
		valStr = strings.TrimSpace(strings.TrimSuffix(valStr, " kB"))
		val, err := strconv.ParseInt(valStr, 10, 64)
		if err != nil || val < 0 || val > math.MaxInt64/1024 {
			continue // malformed or out-of-range value
		}
		valBytes := val * 1024 // kB to bytes

		switch key {
		case "MemTotal":
			data.TotalBytes = valBytes
		case "MemFree":
			data.FreeBytes = valBytes
		case "MemAvailable":
			data.AvailableBytes = valBytes
		case "Cached":
			data.CachedBytes = valBytes
		case "Buffers":
			data.BuffersBytes = valBytes
		case "SwapTotal":
			data.SwapTotalBytes = valBytes
		case "SwapFree":
			data.SwapUsedBytes = data.SwapTotalBytes - valBytes
		case "Dirty":
			data.DirtyBytes = valBytes
		// HugePages_* are page counts without a kB suffix. Parse them as int
		// directly so a value that does not fit is rejected, not truncated.
		case "HugePages_Total":
			if n, err := strconv.Atoi(valStr); err == nil {
				data.HugePagesTotal = n
			}
		case "HugePages_Free":
			if n, err := strconv.Atoi(valStr); err == nil {
				data.HugePagesFree = n
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	if data.TotalBytes == 0 {
		return fmt.Errorf("parse %s: no valid MemTotal", path)
	}
	return nil
}

// parseVmstatFull reads /proc/vmstat, populates MemoryData fields AND returns raw counters for rate computation.
// This is used for the second sample (after the interval sleep).
func (c *MemoryCollector) parseVmstatFull(data *report.MemoryData) map[string]int64 {
	f, err := os.Open(filepath.Join(c.procRoot, "vmstat"))
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()

	r := &report.ReclaimStats{}
	raw := make(map[string]int64)
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) != 2 {
			continue
		}
		val, _ := strconv.ParseInt(fields[1], 10, 64)
		switch fields[0] {
		case "pgmajfault":
			data.MajorFaults = val
		case "pgfault":
			data.MinorFaults = val
		case "pgscan_direct":
			r.PgscanDirect = val
			raw[fields[0]] = val
		case "pgscan_kswapd":
			r.PgscanKswapd = val
		case "pgsteal_direct":
			r.PgstealDirect = val
		case "pgsteal_kswapd":
			r.PgstealKswapd = val
		case "allocstall_normal":
			r.AllocstallNormal = val
			raw[fields[0]] = val
		case "allocstall_dma":
			r.AllocstallDMA = val
		case "allocstall_movable":
			r.AllocstallMovable = val
		case "compact_stall":
			r.CompactStall = val
			raw[fields[0]] = val
		case "compact_success":
			r.CompactSuccess = val
		case "compact_fail":
			r.CompactFail = val
		case "thp_fault_alloc":
			r.THPFaultAlloc = val
		case "thp_collapse_alloc":
			r.THPCollapseAlloc = val
		case "thp_split_page":
			r.THPSplitPage = val
			raw[fields[0]] = val
		}
		if strings.HasPrefix(fields[0], "allocstall_") {
			r.AllocstallTotal += val
			raw["allocstall_total"] = r.AllocstallTotal
		}
	}
	data.Reclaim = r
	return raw
}

// parseVmstatRaw returns key vmstat counters as a map for the first-sample reading.
func (c *MemoryCollector) parseVmstatRaw() map[string]int64 {
	f, err := os.Open(filepath.Join(c.procRoot, "vmstat"))
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()

	m := make(map[string]int64)
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) != 2 {
			continue
		}
		switch fields[0] {
		case "pgscan_direct", "compact_stall", "thp_split_page", "allocstall_normal":
			m[fields[0]], _ = strconv.ParseInt(fields[1], 10, 64)
		}
		if strings.HasPrefix(fields[0], "allocstall_") {
			value, _ := strconv.ParseInt(fields[1], 10, 64)
			m["allocstall_total"] += value
		}
	}
	return m
}

// computeReclaimRates computes per-second rates for reclaim counters.
func (*MemoryCollector) computeReclaimRates(data *report.MemoryData, v1, v2 map[string]int64, secs float64) {
	if data == nil || data.Reclaim == nil || v1 == nil || v2 == nil || secs <= 0 {
		return
	}
	if d := v2["pgscan_direct"] - v1["pgscan_direct"]; d > 0 {
		data.Reclaim.DirectReclaimRate = float64(d) / secs
	}
	if d := v2["compact_stall"] - v1["compact_stall"]; d > 0 {
		data.Reclaim.CompactStallRate = float64(d) / secs
	}
	if d := v2["thp_split_page"] - v1["thp_split_page"]; d > 0 {
		data.Reclaim.THPSplitRate = float64(d) / secs
	}
}

func (c *MemoryCollector) readTHPEnabled() string {
	data, err := os.ReadFile(filepath.Join(c.sysRoot, "kernel", "mm", "transparent_hugepage", "enabled"))
	if err != nil {
		return ""
	}
	// Format: "always [madvise] never" — active in brackets
	content := string(data)
	if idx := strings.Index(content, "["); idx >= 0 {
		end := strings.Index(content[idx:], "]")
		if end > 0 {
			return content[idx+1 : idx+end]
		}
	}
	return strings.TrimSpace(content)
}

func (c *MemoryCollector) readTHPDefrag() string {
	data, err := os.ReadFile(filepath.Join(c.sysRoot, "kernel", "mm", "transparent_hugepage", "defrag"))
	if err != nil {
		return ""
	}
	content := string(data)
	if idx := strings.Index(content, "["); idx >= 0 {
		end := strings.Index(content[idx:], "]")
		if end > 0 {
			return content[idx+1 : idx+end]
		}
	}
	return strings.TrimSpace(content)
}

func (c *MemoryCollector) parseBuddyinfo() map[string][]int {
	f, err := os.Open(filepath.Join(c.procRoot, "buddyinfo"))
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()

	result := make(map[string][]int)
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		// "Node 0, zone   DMA    1    0    1    ..."
		line := scanner.Text()
		parts := strings.SplitN(line, "  ", 2)
		if len(parts) < 2 {
			continue
		}
		// Parse the zone name and counts
		header := strings.TrimSpace(parts[0])
		countStr := strings.TrimSpace(parts[1])
		fields := strings.Fields(countStr)

		var counts []int
		for _, f := range fields {
			v, _ := strconv.Atoi(f)
			counts = append(counts, v)
		}
		if len(counts) > 0 {
			result[header] = counts
		}
	}
	return result
}

func (c *MemoryCollector) parseNUMAStats() []report.NUMANode {
	nodesDir := filepath.Join(c.sysRoot, "devices", "system", "node")
	entries, err := os.ReadDir(nodesDir)
	if err != nil {
		return nil
	}
	var nodes []report.NUMANode
	for _, entry := range entries {
		nodeNum, err := strconv.Atoi(strings.TrimPrefix(entry.Name(), "node"))
		if !strings.HasPrefix(entry.Name(), "node") || err != nil {
			continue
		}
		nodes = append(nodes, readNUMANode(filepath.Join(nodesDir, entry.Name()), nodeNum))
	}
	return nodes
}

func readNUMANode(nodePath string, nodeNum int) report.NUMANode {
	node := report.NUMANode{Node: nodeNum}
	readNUMAMeminfo(nodePath, &node)
	readNUMAStat(nodePath, &node)
	if total := node.NumaHit + node.NumaMiss; total > 0 {
		node.MissRatio = float64(node.NumaMiss) / float64(total) * 100
	}
	if data, err := os.ReadFile(filepath.Join(nodePath, "distance")); err == nil {
		for value := range strings.FieldsSeq(string(data)) {
			parsed, _ := strconv.Atoi(value)
			node.Distance = append(node.Distance, parsed)
		}
	}
	if data, err := os.ReadFile(filepath.Join(nodePath, "cpulist")); err == nil {
		node.CPUs = strings.TrimSpace(string(data))
	}
	return node
}

func readNUMAMeminfo(nodePath string, node *report.NUMANode) {
	file, err := os.Open(filepath.Join(nodePath, "meminfo"))
	if err != nil {
		return
	}
	defer func() { _ = file.Close() }()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		value, _ := strconv.ParseInt(fields[3], 10, 64)
		switch {
		case strings.Contains(line, "MemTotal"):
			node.MemTotalBytes = value * 1024
		case strings.Contains(line, "MemFree"):
			node.MemFreeBytes = value * 1024
		}
	}
}

func readNUMAStat(nodePath string, node *report.NUMANode) {
	file, err := os.Open(filepath.Join(nodePath, "numastat"))
	if err != nil {
		return
	}
	defer func() { _ = file.Close() }()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) != 2 {
			continue
		}
		value, _ := strconv.ParseInt(fields[1], 10, 64)
		switch fields[0] {
		case "numa_hit":
			node.NumaHit = value
		case "numa_miss":
			node.NumaMiss = value
		case "numa_foreign":
			node.NumaForeign = value
		}
	}
}
