package collector

import (
	"github.com/snmp161/melisa/internal/procfs"
	"github.com/snmp161/melisa/internal/report"
)

// Linux 5.13 moved the CFS knobs to debugfs; EEVDF replaced
// sched_min_granularity_ns with base_slice_ns.
func (c *CPUCollector) setSchedulerTunables(data *report.CPUData, resultErrors *sourceErrors) {
	latency, err := procfs.ReadSysctlInt64(c.procRoot, "sys/kernel/sched_latency_ns")
	if err == nil {
		data.SchedLatencyNS = latency
	} else if !c.setDebugSchedulerValue("latency_ns", &data.SchedLatencyNS, resultErrors) {
		resultErrors.add(err)
	}

	granularity, err := procfs.ReadSysctlInt64(c.procRoot, "sys/kernel/sched_min_granularity_ns")
	if err == nil {
		data.SchedMinGranularityNS = granularity
		return
	}
	if c.setDebugSchedulerValue("min_granularity_ns", &data.SchedMinGranularityNS, resultErrors) {
		return
	}
	if c.setDebugSchedulerValue("base_slice_ns", &data.SchedMinGranularityNS, resultErrors) {
		return
	}
	resultErrors.add(err)
}

func (c *CPUCollector) setDebugSchedulerValue(name string, destination *int64, resultErrors *sourceErrors) bool {
	if c.sysRoot == "" {
		return false
	}
	value, err := procfs.ReadSysctlInt64(c.sysRoot, "kernel/debug/sched/"+name)
	if err != nil {
		resultErrors.add(err)
		return false
	}
	*destination = value
	return true
}
