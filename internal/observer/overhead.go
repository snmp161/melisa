package observer

import (
	"fmt"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"syscall"
)

// OverheadSummary captures melisa's own resource consumption during collection.
type OverheadSummary struct {
	SelfPID         int   `json:"self_pid"`
	ChildPIDs       []int `json:"child_pids"`
	CPUUserMs       int64 `json:"cpu_user_ms"`
	CPUSystemMs     int64 `json:"cpu_system_ms"`
	MemoryRSSBytes  int64 `json:"memory_rss_bytes"`
	DiskReadBytes   int64 `json:"disk_read_bytes"`
	DiskWriteBytes  int64 `json:"disk_write_bytes"`
	ContextSwitches int64 `json:"context_switches"`
}

// procSnapshot holds raw values from /proc/[pid]/stat and /proc/[pid]/io.
type procSnapshot struct {
	utime      uint64 // in clock ticks
	stime      uint64
	rss        int64 // in pages
	readBytes  int64
	writeBytes int64
}

// beforeSnapshot stores the initial readings for delta calculation.
type beforeSnapshot struct {
	self          procSnapshot
	selfUsage     syscall.Rusage
	childrenUsage syscall.Rusage
}

// SnapshotBefore records the current resource usage of melisa and its children.
// Call this before starting collectors.
func (t *PIDTracker) SnapshotBefore() {
	t.mu.Lock()
	defer t.mu.Unlock()

	snap := &beforeSnapshot{self: readProcSnapshot(t.selfPID)}
	_ = syscall.Getrusage(syscall.RUSAGE_SELF, &snap.selfUsage)
	_ = syscall.Getrusage(syscall.RUSAGE_CHILDREN, &snap.childrenUsage)
	t.before = snap
}

// SnapshotAfter reads current resource usage and computes the delta
// since SnapshotBefore. Returns a summary of melisa's overhead.
func (t *PIDTracker) SnapshotAfter() OverheadSummary {
	t.mu.RLock()
	before := t.before
	childPIDs := make([]int, 0, len(t.children))
	for pid := range t.children {
		childPIDs = append(childPIDs, pid)
	}
	t.mu.RUnlock()
	slices.Sort(childPIDs)

	summary := OverheadSummary{
		SelfPID:   t.selfPID,
		ChildPIDs: childPIDs,
	}

	if before == nil {
		return summary
	}

	var selfUsage, childrenUsage syscall.Rusage
	_ = syscall.Getrusage(syscall.RUSAGE_SELF, &selfUsage)
	_ = syscall.Getrusage(syscall.RUSAGE_CHILDREN, &childrenUsage)

	selfNow := readProcSnapshot(t.selfPID)
	summary.CPUUserMs = timevalIncrease(before.selfUsage.Utime, selfUsage.Utime) +
		timevalIncrease(before.childrenUsage.Utime, childrenUsage.Utime)
	summary.CPUSystemMs = timevalIncrease(before.selfUsage.Stime, selfUsage.Stime) +
		timevalIncrease(before.childrenUsage.Stime, childrenUsage.Stime)
	summary.MemoryRSSBytes = selfNow.rss*int64(os.Getpagesize()) + kibToBytes(childrenUsage.Maxrss)
	summary.ContextSwitches = counterIncrease(before.selfUsage.Nvcsw, selfUsage.Nvcsw) +
		counterIncrease(before.selfUsage.Nivcsw, selfUsage.Nivcsw) +
		counterIncrease(before.childrenUsage.Nvcsw, childrenUsage.Nvcsw) +
		counterIncrease(before.childrenUsage.Nivcsw, childrenUsage.Nivcsw)
	summary.DiskReadBytes = counterIncrease(before.self.readBytes, selfNow.readBytes)
	summary.DiskWriteBytes = counterIncrease(before.self.writeBytes, selfNow.writeBytes)

	return summary
}

func timevalIncrease(before, after syscall.Timeval) int64 {
	beforeMs := timevalToMs(before)
	afterMs := timevalToMs(after)
	return counterIncrease(beforeMs, afterMs)
}

func timevalToMs(value syscall.Timeval) int64 {
	if value.Sec > math.MaxInt64/1000 {
		return math.MaxInt64
	}
	return value.Sec*1000 + value.Usec/1000
}

func kibToBytes(value int64) int64 {
	if value > math.MaxInt64/1024 {
		return math.MaxInt64
	}
	return value * 1024
}

func counterIncrease(before, after int64) int64 {
	if after < before {
		return 0
	}
	return after - before
}

// readProcSnapshot reads /proc/[pid]/stat and /proc/[pid]/io for the given PID.
// Returns zero values if the process no longer exists (race-safe).
func readProcSnapshot(pid int) procSnapshot {
	var snap procSnapshot

	// Read /proc/[pid]/stat
	statData, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return snap
	}
	snap = parseProcStat(string(statData))

	// Read /proc/[pid]/io (may require same-user or root)
	ioData, err := os.ReadFile(fmt.Sprintf("/proc/%d/io", pid))
	if err != nil {
		return snap // stat data is still useful
	}
	snap.readBytes, snap.writeBytes = parseProcIO(string(ioData))

	return snap
}

// parseProcStat extracts utime, stime, rss from /proc/[pid]/stat content.
func parseProcStat(content string) procSnapshot {
	var snap procSnapshot

	// Find end of comm field: last ")" in the line
	commEnd := strings.LastIndex(content, ")")
	if commEnd < 0 || commEnd+2 >= len(content) {
		return snap
	}

	fields := strings.Fields(content[commEnd+2:])
	// fields[0]=state, fields[11]=utime, fields[12]=stime, fields[21]=rss
	if len(fields) > 12 {
		snap.utime, _ = strconv.ParseUint(fields[11], 10, 64)
		snap.stime, _ = strconv.ParseUint(fields[12], 10, 64)
	}
	if len(fields) > 21 {
		snap.rss, _ = strconv.ParseInt(fields[21], 10, 64)
	}

	return snap
}

// parseProcIO extracts read_bytes and write_bytes from /proc/[pid]/io.
func parseProcIO(content string) (readBytes, writeBytes int64) {
	for line := range strings.SplitSeq(content, "\n") {
		fields := strings.SplitN(line, ": ", 2)
		if len(fields) != 2 {
			continue
		}
		val, _ := strconv.ParseInt(strings.TrimSpace(fields[1]), 10, 64)
		switch fields[0] {
		case "read_bytes":
			readBytes = val
		case "write_bytes":
			writeBytes = val
		}
	}
	return
}
