// CPU collector (Tier 1): /proc/stat delta sampling, load average,
// context switches, per-CPU breakdown, CFS scheduler params.
package collector

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/snmp161/melisa/internal/model"
)

// CPUCollector gathers CPU metrics from procfs (Tier 1).
type CPUCollector struct {
	procRoot string
}

func NewCPUCollector(procRoot string) *CPUCollector {
	return &CPUCollector{procRoot: procRoot}
}

func (c *CPUCollector) Name() string     { return "cpu_utilization" }
func (c *CPUCollector) Category() string { return "cpu" }
func (c *CPUCollector) Available() Availability {
	return Availability{Tier: 1}
}

// cpuTimes holds jiffies for each CPU state.
type cpuTimes struct {
	user    uint64
	nice    uint64
	system  uint64
	idle    uint64
	iowait  uint64
	irq     uint64
	softirq uint64
	steal   uint64
}

func (t cpuTimes) total() uint64 {
	return t.user + t.nice + t.system + t.idle + t.iowait + t.irq + t.softirq + t.steal
}

// since returns the per-state increase from before to t. A state counter
// that decreased contributes zero: proc(5) notes that iowait can decrease.
func (t cpuTimes) since(before cpuTimes) cpuTimes {
	return cpuTimes{
		user:    increase(before.user, t.user),
		nice:    increase(before.nice, t.nice),
		system:  increase(before.system, t.system),
		idle:    increase(before.idle, t.idle),
		iowait:  increase(before.iowait, t.iowait),
		irq:     increase(before.irq, t.irq),
		softirq: increase(before.softirq, t.softirq),
		steal:   increase(before.steal, t.steal),
	}
}

// increase returns after-before for a cumulative counter, or zero when the
// counter decreased.
func increase(before, after uint64) uint64 {
	if after < before {
		return 0
	}
	return after - before
}

func (c *CPUCollector) Collect(ctx context.Context, cfg CollectConfig) (*model.Result, error) {
	startTime := time.Now()

	// Two-point sampling for delta calculation
	sample1, perCPU1, ctxSw1, err := c.readProcStat()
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

	sample2, perCPU2, ctxSw2, err := c.readProcStat()
	if err != nil {
		return nil, err
	}

	// Compute overall CPU percentages from delta
	data, err := c.computeDelta(sample1, sample2)
	if err != nil {
		return nil, err
	}

	// Context switches per second
	data.ContextSwitchesPerSec = int64(float64(increase(ctxSw1, ctxSw2)) / interval.Seconds())

	// Load average
	data.LoadAvg1, data.LoadAvg5, data.LoadAvg15 = c.readLoadAvg()

	// Number of CPUs
	data.NumCPUs = runtime.NumCPU()

	// Per-CPU deltas
	data.PerCPU = c.computePerCPUDeltas(perCPU1, perCPU2)

	// CFS scheduler parameters
	data.SchedLatencyNS = readSysctlInt64(c.procRoot, "sys/kernel/sched_latency_ns")
	data.SchedMinGranularityNS = readSysctlInt64(c.procRoot, "sys/kernel/sched_min_granularity_ns")

	// CPU PSI pressure
	c.parseCPUPSI(data)

	return &model.Result{
		Collector: c.Name(),
		Category:  c.Category(),
		Tier:      1,
		StartTime: startTime,
		EndTime:   time.Now(),
		Data:      data,
	}, nil
}

// readProcStat parses /proc/stat and returns aggregate + per-CPU times + context switch count.
// It returns an error when the file cannot be read or the aggregate cpu line
// is missing, truncated, or malformed. Malformed per-CPU lines are skipped.
func (c *CPUCollector) readProcStat() (cpuTimes, map[int]cpuTimes, uint64, error) {
	path := filepath.Join(c.procRoot, "stat")
	f, err := os.Open(path)
	if err != nil {
		return cpuTimes{}, nil, 0, err
	}
	defer func() { _ = f.Close() }()

	var aggregate cpuTimes
	haveAggregate := false
	perCPU := make(map[int]cpuTimes)
	var ctxSwitches uint64

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}

		if fields[0] == "cpu" {
			aggregate, err = parseCPULine(fields)
			if err != nil {
				return cpuTimes{}, nil, 0, fmt.Errorf("parse %s: %w", path, err)
			}
			haveAggregate = true
		} else if strings.HasPrefix(fields[0], "cpu") {
			cpuNum, err := strconv.Atoi(strings.TrimPrefix(fields[0], "cpu"))
			if err != nil {
				continue
			}
			if times, err := parseCPULine(fields); err == nil {
				perCPU[cpuNum] = times
			}
		} else if fields[0] == "ctxt" {
			ctxSwitches, _ = strconv.ParseUint(fields[1], 10, 64)
		}
	}
	if err := scanner.Err(); err != nil {
		return cpuTimes{}, nil, 0, fmt.Errorf("read %s: %w", path, err)
	}
	if !haveAggregate {
		return cpuTimes{}, nil, 0, fmt.Errorf("parse %s: no aggregate cpu line", path)
	}

	return aggregate, perCPU, ctxSwitches, nil
}

// parseCPULine parses the first eight time values (user through steal) of a
// /proc/stat cpu line.
func parseCPULine(fields []string) (cpuTimes, error) {
	if len(fields) < 9 {
		return cpuTimes{}, fmt.Errorf("%s line has %d values, want at least 8", fields[0], len(fields)-1)
	}
	var v [8]uint64
	for i := range v {
		n, err := strconv.ParseUint(fields[i+1], 10, 64)
		if err != nil {
			return cpuTimes{}, fmt.Errorf("%s line: %w", fields[0], err)
		}
		v[i] = n
	}
	return cpuTimes{
		user:    v[0],
		nice:    v[1],
		system:  v[2],
		idle:    v[3],
		iowait:  v[4],
		irq:     v[5],
		softirq: v[6],
		steal:   v[7],
	}, nil
}

// computeDelta returns CPU percentages for the interval between two samples.
// It returns an error when the counters did not advance: the interval then
// has no data, and zero percentages would read as 100% utilization.
func (c *CPUCollector) computeDelta(before, after cpuTimes) (*model.CPUData, error) {
	d := after.since(before)
	if d.total() == 0 {
		return nil, fmt.Errorf("CPU time counters in %s did not advance between samples",
			filepath.Join(c.procRoot, "stat"))
	}
	total := float64(d.total())

	return &model.CPUData{
		UserPct:    float64(d.user+d.nice) / total * 100,
		SystemPct:  float64(d.system) / total * 100,
		IOWaitPct:  float64(d.iowait) / total * 100,
		IdlePct:    float64(d.idle) / total * 100,
		StealPct:   float64(d.steal) / total * 100,
		IRQPct:     float64(d.irq) / total * 100,
		SoftIRQPct: float64(d.softirq) / total * 100,
	}, nil
}

func (c *CPUCollector) computePerCPUDeltas(before, after map[int]cpuTimes) []model.PerCPU {
	// Collect and sort CPU numbers for deterministic output order
	cpuNums := make([]int, 0, len(after))
	for cpuNum := range after {
		cpuNums = append(cpuNums, cpuNum)
	}
	sort.Ints(cpuNums)

	var result []model.PerCPU
	for _, cpuNum := range cpuNums {
		afterTimes := after[cpuNum]
		beforeTimes, ok := before[cpuNum]
		if !ok {
			continue
		}
		d := afterTimes.since(beforeTimes)
		if d.total() == 0 {
			continue
		}
		totalDelta := float64(d.total())
		result = append(result, model.PerCPU{
			CPU:       cpuNum,
			UserPct:   float64(d.user+d.nice) / totalDelta * 100,
			SystemPct: float64(d.system) / totalDelta * 100,
			IOWaitPct: float64(d.iowait) / totalDelta * 100,
			IdlePct:   float64(d.idle) / totalDelta * 100,
		})
	}
	return result
}

func (c *CPUCollector) parseCPUPSI(data *model.CPUData) {
	f, err := os.Open(filepath.Join(c.procRoot, "pressure", "cpu"))
	if err != nil {
		return // PSI not available (kernel < 4.20)
	}
	defer func() { _ = f.Close() }()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		fields := strings.Fields(line)
		if len(fields) < 3 || fields[0] != "some" {
			continue
		}
		for _, field := range fields[1:] {
			parts := strings.SplitN(field, "=", 2)
			if len(parts) != 2 {
				continue
			}
			val, _ := strconv.ParseFloat(parts[1], 64)
			switch parts[0] {
			case "avg10":
				data.PSISome10 = val
			case "avg60":
				data.PSISome60 = val
			}
		}
	}
}

func (c *CPUCollector) readLoadAvg() (float64, float64, float64) {
	data, err := os.ReadFile(filepath.Join(c.procRoot, "loadavg"))
	if err != nil {
		return 0, 0, 0
	}
	fields := strings.Fields(string(data))
	if len(fields) < 3 {
		return 0, 0, 0
	}
	la1, _ := strconv.ParseFloat(fields[0], 64)
	la5, _ := strconv.ParseFloat(fields[1], 64)
	la15, _ := strconv.ParseFloat(fields[2], 64)
	return la1, la5, la15
}
