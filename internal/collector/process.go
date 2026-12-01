// Process collector (Tier 1): /proc/[pid]/stat, /proc/[pid]/status,
// /proc/[pid]/fd, top processes by CPU and memory.
package collector

import (
	"cmp"
	"context"
	"fmt"
	"github.com/snmp161/melisa/internal/report"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// ProcessCollector gathers per-process metrics for top consumers (Tier 1).
type ProcessCollector struct {
	procRoot string
}

func NewProcessCollector(procRoot string) *ProcessCollector {
	return &ProcessCollector{procRoot: procRoot}
}

func (*ProcessCollector) Name() string              { return string(report.CollectorProcessInfo) }
func (*ProcessCollector) Category() report.Category { return report.CategoryProcess }
func (c *ProcessCollector) Available() Availability {
	return Availability{Tier: 1}
}

func (c *ProcessCollector) Collect(ctx context.Context, cfg CollectConfig) (*report.Result, error) {
	start := time.Now()

	// Get total memory for percentage calculation
	var resultErrors []string
	totalMem := c.getTotalMemory()
	if totalMem == 0 {
		resultErrors = append(resultErrors, fmt.Sprintf(
			"no valid MemTotal in %s: mem_pct not computed", filepath.Join(c.procRoot, "meminfo")))
	}

	// Get clock ticks per second (typically 100)
	clkTck := 100.0

	// Read all PIDs first pass for CPU baseline
	pids1, err := c.readAllPIDs()
	if err != nil {
		return nil, err
	}

	// Wait for sample interval
	interval := cfg.SampleInterval
	if interval == 0 {
		interval = 1 * time.Second
	}
	select {
	case <-time.After(interval):
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	// Second pass
	pids2, err := c.readAllPIDs()
	if err != nil {
		return nil, err
	}

	// Calculate CPU deltas
	var processes []report.ProcessInfo
	var totalProcs, running, sleeping, zombie int
	var excludedPIDs []int

	// Build target PID set for --pid filtering
	targetPIDSet := make(map[int]bool)
	for _, p := range cfg.TargetPIDs {
		targetPIDSet[p] = true
	}
	hasTargetPIDs := len(targetPIDSet) > 0

	// Build target cgroup set for --cgroup filtering
	hasTargetCgroups := len(cfg.TargetCgroups) > 0

	for pid, p2 := range pids2 {
		totalProcs++
		switch p2.state {
		case "R":
			running++
		case "S", "D":
			sleeping++
		case "Z":
			zombie++
		}

		cpuPct := 0.0
		if p1, ok := pids1[pid]; ok {
			cpuPct = cpuPercent(p1, p2, clkTck, interval)
		}

		memPct := 0.0
		if totalMem > 0 {
			memPct = float64(p2.rss*int64(os.Getpagesize())) / float64(totalMem) * 100
		}

		pi := report.ProcessInfo{
			PID:     pid,
			Comm:    p2.comm,
			CPUPct:  cpuPct,
			MemRSS:  p2.rss * 4096, // pages to bytes
			MemPct:  memPct,
			Threads: p2.threads,
			FDs:     p2.fds,
			State:   p2.state,
		}

		// Exclude melisa's own processes from top lists (but keep in totals)
		if cfg.PIDTracker != nil && cfg.PIDTracker.IsOwnPID(pid) {
			excludedPIDs = append(excludedPIDs, pid)
			continue
		}

		// --pid filter: only include target PIDs in process list
		if hasTargetPIDs && !targetPIDSet[pid] {
			continue
		}

		// --cgroup filter: only include processes in target cgroups
		if hasTargetCgroups && !c.pidInCgroups(pid, cfg.TargetCgroups) {
			continue
		}

		processes = append(processes, pi)
	}

	// Top 20 by CPU
	slices.SortFunc(processes, func(a, b report.ProcessInfo) int { return cmp.Compare(b.CPUPct, a.CPUPct) })
	n := min(20, len(processes))
	topCPU := make([]report.ProcessInfo, n)
	copy(topCPU, processes[:n])

	// Top 20 by memory
	slices.SortFunc(processes, func(a, b report.ProcessInfo) int { return cmp.Compare(b.MemRSS, a.MemRSS) })
	n = min(20, len(processes))
	topMem := make([]report.ProcessInfo, n)
	copy(topMem, processes[:n])

	data := &report.ProcessData{
		TopByCPU:     topCPU,
		TopByMem:     topMem,
		Total:        totalProcs,
		Running:      running,
		Sleeping:     sleeping,
		Zombie:       zombie,
		ExcludedPIDs: excludedPIDs,
	}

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

type procStat struct {
	comm    string
	state   string
	utime   uint64
	stime   uint64
	rss     int64
	threads int
	fds     int
}

// cpuPercent returns a process's CPU usage between two samples. CPU time
// that decreased means the PID was reused by a new process between the
// samples, so there is no usage to report.
func cpuPercent(before, after procStat, clkTck float64, interval time.Duration) float64 {
	b, a := before.utime+before.stime, after.utime+after.stime
	if a < b {
		return 0
	}
	return float64(a-b) / clkTck / interval.Seconds() * 100
}

// readAllPIDs reads the stat of every process under procRoot. It returns an
// error when procRoot cannot be listed or contains no readable process.
func (c *ProcessCollector) readAllPIDs() (map[int]procStat, error) {
	entries, err := os.ReadDir(c.procRoot)
	if err != nil {
		return nil, err
	}

	result := make(map[int]procStat)
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}

		ps, err := c.readProcPID(pid)
		if err != nil {
			continue
		}
		result[pid] = ps
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("no readable processes in %s", c.procRoot)
	}
	return result, nil
}

func (c *ProcessCollector) readProcPID(pid int) (procStat, error) {
	pidPath := filepath.Join(c.procRoot, strconv.Itoa(pid))

	// Read /proc/[pid]/stat
	statData, err := os.ReadFile(filepath.Join(pidPath, "stat"))
	if err != nil {
		return procStat{}, err
	}

	// Parse stat — tricky because comm can contain spaces and parens
	statStr := string(statData)
	commStart := strings.Index(statStr, "(")
	commEnd := strings.LastIndex(statStr, ")")
	if commStart < 0 || commEnd < 0 {
		return procStat{}, fmt.Errorf("malformed stat")
	}

	comm := statStr[commStart+1 : commEnd]
	rest := strings.Fields(statStr[commEnd+2:])
	// rest[0]=state, rest[11]=utime, rest[12]=stime, rest[17]=threads, rest[21]=rss

	ps := procStat{comm: comm}
	if len(rest) > 0 {
		ps.state = rest[0]
	}
	if len(rest) > 12 {
		ps.utime, _ = strconv.ParseUint(rest[11], 10, 64)
		ps.stime, _ = strconv.ParseUint(rest[12], 10, 64)
	}
	if len(rest) > 17 {
		ps.threads, _ = strconv.Atoi(rest[17])
	}
	if len(rest) > 21 {
		ps.rss, _ = strconv.ParseInt(rest[21], 10, 64)
	}

	// Count FDs
	fdEntries, err := os.ReadDir(filepath.Join(pidPath, "fd"))
	if err == nil {
		ps.fds = len(fdEntries)
	}

	return ps, nil
}

// pidInCgroups checks whether a PID belongs to a target cgroup or its descendants.
func (c *ProcessCollector) pidInCgroups(pid int, targets []string) bool {
	cgroupPath := filepath.Join(c.procRoot, strconv.Itoa(pid), "cgroup")
	data, err := os.ReadFile(cgroupPath)
	if err != nil {
		return false
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		parts := strings.SplitN(line, ":", 3)
		if len(parts) != 3 {
			continue
		}
		for _, target := range targets {
			if cgroupPathMatches(parts[2], target) {
				return true
			}
		}
	}
	return false
}

func (c *ProcessCollector) getTotalMemory() int64 {
	data, err := os.ReadFile(filepath.Join(c.procRoot, "meminfo"))
	if err != nil {
		return 0
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		if strings.HasPrefix(line, "MemTotal:") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				v, _ := strconv.ParseInt(fields[1], 10, 64)
				return v * 1024 // kB to bytes
			}
		}
	}
	return 0
}
