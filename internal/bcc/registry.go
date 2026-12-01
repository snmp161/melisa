package bcc

import (
	"fmt"
	"github.com/snmp161/melisa/internal/report"
	"time"
)

// ToolSpec defines how to invoke and parse a specific BCC tool.
type CostClass uint8

const (
	CostNormal CostClass = iota
	CostExpensive
)

type ToolSpec struct {
	CostClass  CostClass
	Name       string                                                  // "biolatency"
	Binary     string                                                  // "biolatency" (resolved via security checker)
	Category   report.Category                                         // categoryDisk
	NeedsRoot  bool                                                    // true for most BCC tools
	OutputType OutputType                                              // determines parser
	PIDFlag    string                                                  // "-p" if tool supports PID filtering, empty otherwise
	Args       []string                                                // invocation args; durationArgument is substituted
	Parser     func(raw string, maxEvents int) (*report.Result, error) // parses stdout to Result
}

// OutputType classifies the parser to use.
type OutputType int

const (
	HistogramOutput        OutputType = iota // runqlat, biolatency, cpudist, tcprtt
	HistogramPerDiskOutput                   // biolatency -D
	TabularOutput                            // tcpconnlat, tcpretrans, gethostlatency, biosnoop
	FoldedOutput                             // profile -f, offcputime -f
	PeriodicOutput                           // cachestat, slabratetop
	TracingOutput                            // tcpdrop (event + kernel stack)
	JSONOutput                               // biolatency -j (newer BCC)
)

// Registry returns the tool specifications keyed by tool name.
func Registry() map[string]*ToolSpec {
	specs := map[string]*ToolSpec{
		"runqlat": {
			Name: "runqlat", Binary: "runqlat", Category: categoryCPU,
			NeedsRoot: true, OutputType: HistogramOutput, PIDFlag: "-p",
			Args:   []string{"-m", durationArgument, "1"},
			Parser: ResultParser(ParseRunqlat),
		},
		"runqlen": {
			Name: "runqlen", Binary: "runqlen", Category: categoryCPU,
			NeedsRoot: true, OutputType: HistogramOutput,
			Args:   []string{durationArgument, "1"},
			Parser: HistogramResultParser("runqlen", categoryCPU, "run_queue_length", "slots"),
		},
		"cpudist": {
			Name: "cpudist", Binary: "cpudist", Category: categoryCPU,
			NeedsRoot: true, OutputType: HistogramOutput, PIDFlag: "-p",
			Args:   []string{durationArgument, "1"},
			Parser: HistogramResultParser("cpudist", categoryCPU, "cpu_distribution", "us"),
		},
		biolatencyTool: {
			Name: biolatencyTool, Binary: biolatencyTool, Category: categoryDisk,
			NeedsRoot: true, OutputType: HistogramPerDiskOutput,
			Args:   []string{"-D", durationArgument, "1"},
			Parser: ResultParser(ParseBiolatency),
		},
		toolBiosnoop: {
			Name: toolBiosnoop, Binary: toolBiosnoop, Category: categoryDisk,
			NeedsRoot: true, OutputType: TabularOutput,
			Args:   []string{"-d", durationArgument},
			Parser: ParseBiosnoop,
		},
		toolExt4slower: {
			Name: toolExt4slower, Binary: toolExt4slower, Category: categoryDisk,
			NeedsRoot: true, OutputType: TabularOutput, PIDFlag: "-p",
			Args:   []string{"1", durationArgument},
			Parser: TabularResultParser(toolExt4slower, categoryDisk),
		},
		toolFileslower: {
			Name: toolFileslower, Binary: toolFileslower, Category: categoryDisk,
			NeedsRoot: true, OutputType: TabularOutput, PIDFlag: "-p",
			Args:   []string{"1", durationArgument},
			Parser: TabularResultParser(toolFileslower, categoryDisk),
		},
		"bitesize": {
			Name: "bitesize", Binary: "bitesize", Category: categoryDisk,
			NeedsRoot: true, OutputType: HistogramOutput,
			Args:   []string{durationArgument, "1"},
			Parser: HistogramResultParser("bitesize", categoryDisk, "io_size", "bytes"),
		},
		toolTCPConnlat: {
			Name: toolTCPConnlat, Binary: toolTCPConnlat, Category: categoryNetwork,
			NeedsRoot: true, OutputType: TabularOutput, PIDFlag: "-p",
			Args:   nil, // event-based tool — no duration arg, killed by context timeout
			Parser: ParseTcpconnlat,
		},
		toolTCPRetrans: {
			Name: toolTCPRetrans, Binary: toolTCPRetrans, Category: categoryNetwork,
			NeedsRoot: true, OutputType: TabularOutput,
			Args:   nil, // event-based tool — no duration arg, killed by context timeout
			Parser: ParseTcpretrans,
		},
		"tcprtt": {
			Name: "tcprtt", Binary: "tcprtt", Category: categoryNetwork,
			NeedsRoot: true, OutputType: HistogramOutput,
			Args:   []string{durationArgument},
			Parser: ResultParser(ParseTcprtt),
		},
		toolGethostlatency: {
			Name: toolGethostlatency, Binary: toolGethostlatency, Category: categoryNetwork,
			NeedsRoot: true, OutputType: TabularOutput, PIDFlag: "-p",
			Args:   nil, // event-based tool — no duration arg, killed by context timeout
			Parser: ParseGethostlatency,
		},
		toolTCPDrop: {
			Name: toolTCPDrop, Binary: toolTCPDrop, Category: categoryNetwork,
			NeedsRoot: true, OutputType: TracingOutput,
			Args:   nil, // event-based tool — no duration arg, killed by context timeout
			Parser: ParseTcpdrop,
		},
		toolTCPStates: {
			Name: toolTCPStates, Binary: toolTCPStates, Category: categoryNetwork,
			NeedsRoot: true, OutputType: TabularOutput,
			Args:   nil, // event-based tool — no duration arg, killed by context timeout
			Parser: TabularResultParser(toolTCPStates, categoryNetwork),
		},
		toolProfile: {
			Name: toolProfile, Binary: toolProfile, Category: categoryStacktrace,
			NeedsRoot: true, OutputType: FoldedOutput, PIDFlag: "-p",
			Args:   []string{"-af", durationArgument},
			Parser: ResultParser(ParseProfileStacks),
		},
		toolOffCPUTime: {
			Name: toolOffCPUTime, Binary: toolOffCPUTime, Category: categoryStacktrace,
			NeedsRoot: true, OutputType: FoldedOutput, PIDFlag: "-p",
			Args:   []string{"-fK", durationArgument},
			Parser: ResultParser(ParseOffcputime),
		},
		toolCachestat: {
			Name: toolCachestat, Binary: toolCachestat, Category: categoryMemory,
			NeedsRoot: true, OutputType: PeriodicOutput,
			Args:   []string{durationArgument, "1"},
			Parser: ParseCachestat,
		},
		toolExecsnoop: {
			Name: toolExecsnoop, Binary: toolExecsnoop, Category: categoryProcess,
			NeedsRoot: true, OutputType: TabularOutput,
			Args:   []string{"-d", durationArgument},
			Parser: ParseExecsnoop,
		},
		"hardirqs": {
			Name: "hardirqs", Binary: "hardirqs", Category: categoryCPU,
			NeedsRoot: true, OutputType: HistogramOutput,
			Args:   []string{durationArgument, "1"},
			Parser: HistogramResultParser("hardirqs", categoryCPU, "hardirq_time", "us"),
		},
		"softirqs": {
			Name: "softirqs", Binary: "softirqs", Category: categoryCPU,
			NeedsRoot: true, OutputType: HistogramOutput,
			Args:   []string{durationArgument, "1"},
			Parser: HistogramResultParser("softirqs", categoryCPU, "softirq_time", "us"),
		},

		// --- Group 1: TabularOutput tools ---

		// Applications/Process category
		toolOpensnoop: {
			Name: toolOpensnoop, Binary: toolOpensnoop, Category: categoryProcess,
			NeedsRoot: true, OutputType: TabularOutput, PIDFlag: "-p",
			Args:   []string{"-d", durationArgument},
			Parser: TabularResultParser(toolOpensnoop, categoryProcess),
		},
		"killsnoop": {
			Name: "killsnoop", Binary: "killsnoop", Category: categoryProcess,
			NeedsRoot: true, OutputType: TabularOutput, PIDFlag: "-p",
			Args:   nil, // event-based tool — no duration arg, killed by context timeout
			Parser: TabularResultParser("killsnoop", categoryProcess),
		},
		"threadsnoop": {
			Name: "threadsnoop", Binary: "threadsnoop", Category: categoryProcess,
			NeedsRoot: true, OutputType: TabularOutput,
			Args:   nil, // event-based tool — no duration arg, killed by context timeout
			Parser: TabularResultParser("threadsnoop", categoryProcess),
		},
		"syncsnoop": {
			Name: "syncsnoop", Binary: "syncsnoop", Category: categoryProcess,
			NeedsRoot: true, OutputType: TabularOutput,
			Args:   nil, // event-based tool — no duration arg, killed by context timeout
			Parser: TabularResultParser("syncsnoop", categoryProcess),
		},
		"exitsnoop": {
			Name: "exitsnoop", Binary: "exitsnoop", Category: categoryProcess,
			NeedsRoot: true, OutputType: TabularOutput,
			Args:   nil, // event-based tool — no duration arg, killed by context timeout
			Parser: TabularResultParser("exitsnoop", categoryProcess),
		},
		"statsnoop": {
			Name: "statsnoop", Binary: "statsnoop", Category: categoryProcess,
			NeedsRoot: true, OutputType: TabularOutput, PIDFlag: "-p",
			Args:   []string{"-d", durationArgument},
			Parser: TabularResultParser("statsnoop", categoryProcess),
		},
		"capable": {
			Name: "capable", Binary: "capable", Category: categoryProcess,
			NeedsRoot: true, OutputType: TabularOutput, PIDFlag: "-p",
			Args:   nil, // event-based tool — no duration arg, killed by context timeout
			Parser: TabularResultParser("capable", categoryProcess),
		},

		// VFS/Filesystem category
		toolFilelife: {
			Name: toolFilelife, Binary: toolFilelife, Category: categoryDisk,
			NeedsRoot: true, OutputType: TabularOutput, PIDFlag: "-p",
			Args:   nil, // event-based tool — no duration arg, killed by context timeout
			Parser: TabularResultParser(toolFilelife, categoryDisk),
		},
		toolMountsnoop: {
			Name: toolMountsnoop, Binary: toolMountsnoop, Category: categoryDisk,
			NeedsRoot: true, OutputType: TabularOutput,
			Args:   nil, // event-based tool — no duration arg, killed by context timeout
			Parser: TabularResultParser(toolMountsnoop, categoryDisk),
		},
		toolBtrfsslower: {
			Name: toolBtrfsslower, Binary: toolBtrfsslower, Category: categoryDisk,
			NeedsRoot: true, OutputType: TabularOutput,
			Args:   []string{"1", durationArgument},
			Parser: TabularResultParser(toolBtrfsslower, categoryDisk),
		},
		toolXfsslower: {
			Name: toolXfsslower, Binary: toolXfsslower, Category: categoryDisk,
			NeedsRoot: true, OutputType: TabularOutput,
			Args:   []string{"1", durationArgument},
			Parser: TabularResultParser(toolXfsslower, categoryDisk),
		},
		toolNfsslower: {
			Name: toolNfsslower, Binary: toolNfsslower, Category: categoryDisk,
			NeedsRoot: true, OutputType: TabularOutput,
			Args:   []string{"1", durationArgument},
			Parser: TabularResultParser(toolNfsslower, categoryDisk),
		},
		toolZfsslower: {
			Name: toolZfsslower, Binary: toolZfsslower, Category: categoryDisk,
			NeedsRoot: true, OutputType: TabularOutput,
			Args:   []string{"1", durationArgument},
			Parser: TabularResultParser(toolZfsslower, categoryDisk),
		},

		// Block Device
		"mdflush": {
			Name: "mdflush", Binary: "mdflush", Category: categoryDisk,
			NeedsRoot: true, OutputType: TabularOutput,
			Args:   nil, // event-based tool — no duration arg, killed by context timeout
			Parser: TabularResultParser("mdflush", categoryDisk),
		},

		// Scheduler/CPU
		"runqslower": {
			Name: "runqslower", Binary: "runqslower", Category: categoryCPU,
			NeedsRoot: true, OutputType: TabularOutput, PIDFlag: "-p",
			Args:   []string{"10000", durationArgument},
			Parser: TabularResultParser("runqslower", categoryCPU),
		},
		"cpufreq": {
			Name: "cpufreq", Binary: "cpufreq", Category: categoryCPU,
			NeedsRoot: true, OutputType: TabularOutput,
			Args:   nil, // event-based tool — no duration arg, killed by context timeout
			Parser: TabularResultParser("cpufreq", categoryCPU),
		},
		"cpuunclaimed": {
			Name: "cpuunclaimed", Binary: "cpuunclaimed", Category: categoryCPU,
			NeedsRoot: true, OutputType: TabularOutput,
			Args:   []string{durationArgument, "1"},
			Parser: TabularResultParser("cpuunclaimed", categoryCPU),
		},

		// Network
		"tcpconnect": {
			Name: "tcpconnect", Binary: "tcpconnect", Category: categoryNetwork,
			NeedsRoot: true, OutputType: TabularOutput, PIDFlag: "-p",
			Args:   nil, // event-based tool — no duration arg, killed by context timeout
			Parser: TabularResultParser("tcpconnect", categoryNetwork),
		},
		"tcpaccept": {
			Name: "tcpaccept", Binary: "tcpaccept", Category: categoryNetwork,
			NeedsRoot: true, OutputType: TabularOutput, PIDFlag: "-p",
			Args:   nil, // event-based tool — no duration arg, killed by context timeout
			Parser: TabularResultParser("tcpaccept", categoryNetwork),
		},
		toolTCPLife: {
			Name: toolTCPLife, Binary: toolTCPLife, Category: categoryNetwork,
			NeedsRoot: true, OutputType: TabularOutput, PIDFlag: "-p",
			Args:   nil, // event-based tool — no duration arg, killed by context timeout
			Parser: TabularResultParser(toolTCPLife, categoryNetwork),
		},
		"udpconnect": {
			Name: "udpconnect", Binary: "udpconnect", Category: categoryNetwork,
			NeedsRoot: true, OutputType: TabularOutput,
			Args:   nil, // event-based tool — no duration arg, killed by context timeout
			Parser: TabularResultParser("udpconnect", categoryNetwork),
		},
		"sofdsnoop": {
			Name: "sofdsnoop", Binary: "sofdsnoop", Category: categoryNetwork,
			NeedsRoot: true, OutputType: TabularOutput,
			Args:   nil, // event-based tool — no duration arg, killed by context timeout
			Parser: TabularResultParser("sofdsnoop", categoryNetwork),
		},
		"sockstat": {
			Name: "sockstat", Binary: "sockstat", Category: categoryNetwork,
			NeedsRoot: false, OutputType: TabularOutput,
			Args:   nil,
			Parser: TabularResultParser("sockstat", categoryNetwork),
		},
		toolSkbdrop: {
			Name: toolSkbdrop, Binary: toolSkbdrop, Category: categoryNetwork,
			NeedsRoot: true, OutputType: TracingOutput,
			Args: nil, // event-based tool — no duration arg, killed by context timeout
			Parser: func(raw string, maxEvents int) (*report.Result, error) {
				events, trunc, err := ParseTabularEventsForTool(toolSkbdrop, raw, maxEvents)
				if err != nil {
					return nil, err
				}
				stacks, _ := extractInlineStacks(raw)
				return &report.Result{Collector: toolSkbdrop, Category: categoryNetwork, Tier: 2, Events: events, Stacks: stacks, Truncated: trunc}, nil
			},
		},

		// Virtual Memory
		"oomkill": {
			Name: "oomkill", Binary: "oomkill", Category: categoryMemory,
			NeedsRoot: true, OutputType: TabularOutput,
			Args:   nil, // event-based tool — no duration arg, killed by context timeout
			Parser: TabularResultParser("oomkill", categoryMemory),
		},
		"shmsnoop": {
			Name: "shmsnoop", Binary: "shmsnoop", Category: categoryMemory,
			NeedsRoot: true, OutputType: TabularOutput,
			Args:   nil, // event-based tool — no duration arg, killed by context timeout
			Parser: TabularResultParser("shmsnoop", categoryMemory),
		},
		"drsnoop": {
			Name: "drsnoop", Binary: "drsnoop", Category: categoryMemory,
			NeedsRoot: true, OutputType: TabularOutput,
			Args:   nil, // event-based tool — no duration arg, killed by context timeout
			Parser: TabularResultParser("drsnoop", categoryMemory),
		},

		// Hardware/NUMA
		"numamove": {
			Name: "numamove", Binary: "numamove", Category: categoryMemory,
			NeedsRoot: true, OutputType: TabularOutput,
			Args:   nil, // event-based tool — no duration arg, killed by context timeout
			Parser: TabularResultParser("numamove", categoryMemory),
		},
		"llcstat": {
			Name: "llcstat", Binary: "llcstat", Category: categoryCPU,
			NeedsRoot: true, OutputType: TabularOutput,
			Args:   []string{durationArgument, "1"},
			Parser: TabularResultParser("llcstat", categoryCPU),
		},

		// --- Group 2: HistogramOutput tools ---

		"ext4dist": {
			Name: "ext4dist", Binary: "ext4dist", Category: categoryDisk,
			NeedsRoot: true, OutputType: HistogramOutput, PIDFlag: "-p",
			Args:   []string{durationArgument, "1"},
			Parser: HistogramResultParser("ext4dist", categoryDisk, "ext4_latency", "us"),
		},
		"btrfsdist": {
			Name: "btrfsdist", Binary: "btrfsdist", Category: categoryDisk,
			NeedsRoot: true, OutputType: HistogramOutput,
			Args:   []string{durationArgument, "1"},
			Parser: HistogramResultParser("btrfsdist", categoryDisk, "btrfs_latency", "us"),
		},
		"xfsdist": {
			Name: "xfsdist", Binary: "xfsdist", Category: categoryDisk,
			NeedsRoot: true, OutputType: HistogramOutput, PIDFlag: "-p",
			Args:   []string{durationArgument, "1"},
			Parser: HistogramResultParser("xfsdist", categoryDisk, "xfs_latency", "us"),
		},
		"nfsdist": {
			Name: "nfsdist", Binary: "nfsdist", Category: categoryDisk,
			NeedsRoot: true, OutputType: HistogramOutput,
			Args:   []string{durationArgument, "1"},
			Parser: HistogramResultParser("nfsdist", categoryDisk, "nfs_latency", "us"),
		},
		"zfsdist": {
			Name: "zfsdist", Binary: "zfsdist", Category: categoryDisk,
			NeedsRoot: true, OutputType: HistogramOutput,
			Args:   []string{durationArgument, "1"},
			Parser: HistogramResultParser("zfsdist", categoryDisk, "zfs_latency", "us"),
		},
		"tcpsynbl": {
			Name: "tcpsynbl", Binary: "tcpsynbl", Category: categoryNetwork,
			NeedsRoot: true, OutputType: HistogramOutput,
			Args:   []string{durationArgument, "1"},
			Parser: HistogramResultParser("tcpsynbl", categoryNetwork, "tcp_syn_backlog", "connections"),
		},
		"scsilatency": {
			Name: "scsilatency", Binary: "scsilatency", Category: categoryDisk,
			NeedsRoot: true, OutputType: HistogramOutput,
			Args:   []string{durationArgument, "1"},
			Parser: HistogramResultParser("scsilatency", categoryDisk, "scsi_latency", "us"),
		},
		"nvmelatency": {
			Name: "nvmelatency", Binary: "nvmelatency", Category: categoryDisk,
			NeedsRoot: true, OutputType: HistogramOutput,
			Args:   []string{durationArgument, "1"},
			Parser: HistogramResultParser("nvmelatency", categoryDisk, "nvme_latency", "us"),
		},

		// --- Group 3: FoldedOutput stack tools ---

		toolWakeuptime: {
			Name: toolWakeuptime, Binary: toolWakeuptime, Category: categoryStacktrace,
			NeedsRoot: true, OutputType: FoldedOutput,
			Args:   []string{"-fK", durationArgument},
			Parser: FoldedTimeResultParser(toolWakeuptime, "wakeup"),
		},
		toolOffwaketime: {
			Name: toolOffwaketime, Binary: toolOffwaketime, Category: categoryStacktrace,
			NeedsRoot: true, OutputType: FoldedOutput,
			Args:   []string{"-fK", durationArgument},
			Parser: FoldedTimeResultParser(toolOffwaketime, "off-wake"),
		},
		toolBiostacks: {
			Name: toolBiostacks, Binary: toolBiostacks, Category: categoryStacktrace,
			NeedsRoot: true, OutputType: FoldedOutput,
			Args:   []string{"-f", durationArgument},
			Parser: FoldedCountResultParser(toolBiostacks, "block-io"),
		},
		toolStackcount: {
			Name: toolStackcount, Binary: toolStackcount, Category: categoryStacktrace,
			NeedsRoot: true, OutputType: FoldedOutput, PIDFlag: "-p",
			Args:   []string{"-fK", durationArgument},
			Parser: FoldedCountResultParser(toolStackcount, "function"),
		},

		// --- Group 4: PeriodicOutput tools ---

		toolBiotop: {
			Name: toolBiotop, Binary: toolBiotop, Category: categoryDisk,
			NeedsRoot: true, OutputType: PeriodicOutput, PIDFlag: "-p",
			Args:   []string{durationArgument, "1"},
			Parser: TabularResultParser(toolBiotop, categoryDisk),
		},
		"slabratetop": {
			Name: "slabratetop", Binary: "slabratetop", Category: categoryMemory,
			NeedsRoot: true, OutputType: PeriodicOutput,
			Args:   []string{durationArgument, "1"},
			Parser: TabularResultParser("slabratetop", categoryMemory),
		},
		"vfsstat": {
			Name: "vfsstat", Binary: "vfsstat", Category: categoryDisk,
			NeedsRoot: true, OutputType: PeriodicOutput,
			Args:   []string{durationArgument, "1"},
			Parser: TabularResultParser("vfsstat", categoryDisk),
		},
		"syscount": {
			Name: "syscount", Binary: "syscount", Category: categoryProcess,
			NeedsRoot: true, OutputType: TabularOutput, PIDFlag: "-p",
			Args:   []string{"-d", durationArgument},
			Parser: TabularResultParser("syscount", categoryProcess),
		},

		// --- Group 5: Special tools ---

		toolFunccount: {
			Name: toolFunccount, Binary: toolFunccount, Category: categoryCPU,
			NeedsRoot: true, OutputType: TabularOutput, PIDFlag: "-p",
			Args:   []string{"-d", durationArgument, "tcp_*"},
			Parser: TabularResultParser(toolFunccount, categoryCPU),
		},
		toolMemleak: {
			Name: toolMemleak, Binary: toolMemleak, Category: categoryMemory,
			NeedsRoot: true, OutputType: TabularOutput, PIDFlag: "-p",
			Args: []string{"-a", durationArgument},
			Parser: func(raw string, maxEvents int) (*report.Result, error) {
				events, trunc, err := ParseTabularEventsForTool(toolMemleak, raw, maxEvents)
				if err != nil {
					return nil, err
				}
				stacks, _ := ParseFoldedStacks(raw, "alloc")
				result := &report.Result{Collector: toolMemleak, Category: categoryMemory, Tier: 2, Events: events, Truncated: trunc}
				if len(stacks) > 0 {
					result.Stacks = stacks
				}
				return result, nil
			},
		},
	}
	for _, name := range []string{
		"memleak", toolFunccount, toolStackcount, "profile", "offcputime",
		toolOffwaketime, toolBiostacks, toolWakeuptime, toolBiotop, toolTCPStates, toolTCPLife,
	} {
		specs[name].CostClass = CostExpensive
	}
	return specs
}

const durationArgument = "__MELISA_DURATION__"

func (s *ToolSpec) BuildArgs(duration time.Duration) []string {
	if s.Args == nil {
		return nil
	}
	args := make([]string, len(s.Args))
	for i, arg := range s.Args {
		if arg == durationArgument {
			arg = formatDuration(duration)
		}
		args[i] = arg
	}
	return args
}

func formatDuration(d time.Duration) string {
	secs := max(int(d.Seconds()), 1)
	return fmt.Sprintf("%d", secs)
}
