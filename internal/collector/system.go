// System collector: hostname, kernel version, uptime, dmesg, CPU info,
// filesystem usage, block devices, boot params, PSI.
package collector

import (
	"bufio"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/snmp161/melisa/internal/procfs"
	"github.com/snmp161/melisa/internal/report"
)

// SystemCollector gathers general system information (Tier 1).
type SystemCollector struct {
	procRoot      string
	sysRoot       string
	osReleasePath string
	cmdRun        CommandRunner
}

func NewSystemCollector(procRoot, sysRoot string) *SystemCollector {
	return &SystemCollector{procRoot: procRoot, sysRoot: sysRoot, osReleasePath: "/etc/os-release", cmdRun: &ExecCommandRunner{}}
}

func (*SystemCollector) Name() string              { return string(report.CollectorSystemInfo) }
func (*SystemCollector) Category() report.Category { return report.CategorySystem }
func (c *SystemCollector) Available() Availability {
	return Availability{Tier: 1}
}

func (c *SystemCollector) Collect(ctx context.Context, _ CollectConfig) (*report.Result, error) {
	start := time.Now()

	sysInfo := &report.SystemInfo{}

	// OS identification
	sysInfo.OS = c.readOSRelease()
	sysInfo.Kernel = c.readFile(filepath.Join(c.procRoot, "version"))
	sysInfo.BootParams = c.readFile(filepath.Join(c.procRoot, "cmdline"))

	// Uptime
	if raw := c.readFile(filepath.Join(c.procRoot, "uptime")); raw != "" {
		parts := strings.Fields(raw)
		if len(parts) >= 1 {
			if uptime, ok := finiteFloat(parts[0]); ok {
				sysInfo.UptimeSeconds = int64(uptime)
			}
		}
	}

	// Filesystem info
	sysInfo.Filesystems = c.collectFilesystems(ctx)

	// Block devices
	sysInfo.BlockDevices = c.collectBlockDevices()

	// dmesg errors
	sysInfo.DmesgErrors = c.collectDmesg(ctx)

	return &report.Result{
		Collector: c.Name(),
		Category:  c.Category(),
		Tier:      1,
		StartTime: start,
		EndTime:   time.Now(),
		Data:      sysInfo,
	}, nil
}

// readOSRelease parses /etc/os-release for PRETTY_NAME.
func (c *SystemCollector) readOSRelease() string {
	data, err := os.ReadFile(c.osReleasePath)
	if err != nil {
		return runtime.GOOS
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		if after, ok := strings.CutPrefix(line, "PRETTY_NAME="); ok {
			return strings.Trim(after, "\"")
		}
	}
	return runtime.GOOS
}

func (c *SystemCollector) readFile(path string) string {
	value, _ := procfs.ReadFile(path)
	return value
}

// collectFilesystems runs `df` to get filesystem info.
func (c *SystemCollector) collectFilesystems(ctx context.Context) []report.FilesystemInfo {
	out, err := c.cmdRun.Run(ctx, "df", "-P", "-T")
	if err != nil {
		return nil
	}

	var fss []report.FilesystemInfo
	scanner := bufio.NewScanner(strings.NewReader(string(out)))
	scanner.Scan() // skip header

	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 7 {
			continue
		}
		// fields: Filesystem Type 1024-blocks Used Available Capacity Mounted
		sizeKB, _ := finiteFloat(fields[2])
		usedKB, _ := finiteFloat(fields[3])

		var usedPct float64
		if sizeKB > 0 {
			usedPct = (usedKB / sizeKB) * 100
		}

		fss = append(fss, report.FilesystemInfo{
			Mount:   fields[6],
			Device:  fields[0],
			Type:    fields[1],
			SizeGB:  sizeKB / 1024 / 1024,
			UsedPct: usedPct,
		})
	}
	return fss
}

// collectBlockDevices reads from sysfs.
func (c *SystemCollector) collectBlockDevices() []report.BlockDevice {
	entries, err := os.ReadDir(filepath.Join(c.sysRoot, "block"))
	if err != nil {
		return nil
	}

	var devs []report.BlockDevice
	for _, entry := range entries {
		name := entry.Name()
		basePath := filepath.Join(c.sysRoot, "block", name)

		// Size in 512-byte sectors
		sizeStr := c.readFile(filepath.Join(basePath, "size"))
		sectors, _ := strconv.ParseInt(sizeStr, 10, 64)
		sizeGB := float64(sectors*512) / (1024 * 1024 * 1024)

		// Rotational (0 = SSD, 1 = HDD)
		rotStr := c.readFile(filepath.Join(basePath, "queue", "rotational"))
		devType := "ssd"
		if rotStr == "1" {
			devType = "hdd"
		}

		// Model
		modelStr := c.readFile(filepath.Join(basePath, "device", "model"))

		devs = append(devs, report.BlockDevice{
			Name:   name,
			Type:   devType,
			SizeGB: sizeGB,
			Model:  modelStr,
		})
	}
	return devs
}

// collectDmesg gathers error/warning kernel messages.
func (c *SystemCollector) collectDmesg(ctx context.Context) []report.LogEntry {
	out, err := c.cmdRun.Run(ctx, "dmesg", "--level=err,warn", "-T", "--nopager")
	if err != nil {
		// dmesg may need root; not fatal
		return nil
	}

	var entries []report.LogEntry
	lines := strings.Split(string(out), "\n")
	// Take last 50 entries max
	start := 0
	if len(lines) > 50 {
		start = len(lines) - 50
	}
	for _, line := range lines[start:] {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		// Classify level from dmesg output patterns.
		// Kernels using dmesg -T output lines like:
		//   [Mon Jan 15 10:30:00 2024] error: ...
		// We asked for --level=err,warn, so classify based on content heuristics.
		level := "warn"
		lower := strings.ToLower(line)
		if strings.Contains(lower, "error") || strings.Contains(lower, "fail") ||
			strings.Contains(lower, "panic") || strings.Contains(lower, "bug:") ||
			strings.Contains(lower, "oops") || strings.Contains(lower, "segfault") {
			level = "err"
		}
		entries = append(entries, report.LogEntry{
			Message: line,
			Level:   level,
		})
	}
	return entries
}
