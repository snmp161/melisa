package report

type Category string

const (
	CategoryCPU        Category = "cpu"
	CategoryDisk       Category = "disk"
	CategoryMemory     Category = "memory"
	CategoryNetwork    Category = "network"
	CategoryProcess    Category = "process"
	CategoryStacktrace Category = "stacktrace"
	CategorySystem     Category = "system"
	CategoryContainer  Category = "container"
	CategoryGeneral    Category = "general"
)

type Severity string

const (
	SeverityWarning  Severity = "warning"
	SeverityCritical Severity = "critical"
)

type RecommendationType string

const (
	RecommendationFix          RecommendationType = "fix"
	RecommendationOptimization RecommendationType = "optimization"
)

type CollectorName string

const (
	CollectorCPUUtilization CollectorName = "cpu_utilization"
	CollectorMemoryInfo     CollectorName = "memory_info"
	CollectorDiskStats      CollectorName = "disk_stats"
	CollectorNetworkStats   CollectorName = "network_stats"
	CollectorSystemInfo     CollectorName = "system_info"
	CollectorProcessInfo    CollectorName = "process_info"
	CollectorContainerInfo  CollectorName = "container_info"
	CollectorGPUPCIe        CollectorName = "gpu_pcie"
	CollectorBiolatency     CollectorName = "biolatency"
	CollectorTCPRetrans     CollectorName = "tcpretrans"
	CollectorProfile        CollectorName = "profile"
	CollectorOffCPUTime     CollectorName = "offcputime"
)
