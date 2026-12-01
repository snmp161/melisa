package orchestrator

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/snmp161/melisa/internal/bcc"
	"github.com/snmp161/melisa/internal/collector"
	"github.com/snmp161/melisa/internal/procfs"
	"github.com/snmp161/melisa/internal/report"
)

const minAvailableBytes = int64(1 << 30)

type hostPressure struct {
	availableBytes int64
	loadAverage    float64
	psiSome10      float64
}

func (p hostPressure) reason() string {
	var reasons []string
	if p.availableBytes < minAvailableBytes {
		reasons = append(reasons, fmt.Sprintf("MemAvailable=%dMiB", p.availableBytes/(1024*1024)))
	}
	if p.loadAverage > 2*float64(runtime.NumCPU()) {
		reasons = append(reasons, fmt.Sprintf("load_avg_1=%.2f", p.loadAverage))
	}
	if p.psiSome10 > 20 {
		reasons = append(reasons, fmt.Sprintf("cpu_psi_some10=%.1f%%", p.psiSome10))
	}
	return strings.Join(reasons, ", ")
}

func readHostPressure(procRoot string) hostPressure {
	pressure := hostPressure{availableBytes: int64(^uint64(0) >> 1)}
	if content, err := procfs.ReadFile(filepath.Join(procRoot, "meminfo")); err == nil {
		for line := range strings.SplitSeq(content, "\n") {
			fields := strings.Fields(line)
			if len(fields) >= 2 && fields[0] == "MemAvailable:" {
				kilobytes, _ := strconv.ParseInt(fields[1], 10, 64)
				pressure.availableBytes = kilobytes * 1024
				break
			}
		}
	}
	if content, err := procfs.ReadFile(filepath.Join(procRoot, "loadavg")); err == nil {
		if fields := strings.Fields(content); len(fields) > 0 {
			pressure.loadAverage, _ = strconv.ParseFloat(fields[0], 64)
		}
	}
	if values, err := procfs.ReadPSI(filepath.Join(procRoot, "pressure", "cpu")); err == nil {
		pressure.psiSome10 = values.Some10
	}
	return pressure
}

func (o *Orchestrator) filterExpensive(collectors []collector.Collector) ([]collector.Collector, []*report.Result) {
	pressure := o.preflightFn()
	if o.config.AllowExpensive || pressure.reason() == "" {
		return collectors, nil
	}
	var active []collector.Collector
	var skipped []*report.Result
	registry := bcc.Registry()
	for _, item := range collectors {
		spec := registry[item.Name()]
		if spec == nil || spec.CostClass != bcc.CostExpensive {
			active = append(active, item)
			continue
		}
		now := time.Now()
		reason := "skipped: host pressure: " + pressure.reason() + " (use --allow-expensive to override)"
		o.progress.Log("  [%s] %s", item.Name(), reason)
		skipped = append(skipped, &report.Result{
			Collector: item.Name(), Category: item.Category(), Tier: item.Available().Tier,
			StartTime: now, EndTime: now, Errors: []string{reason},
		})
	}
	return active, skipped
}
