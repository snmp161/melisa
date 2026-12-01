package readiness

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/snmp161/melisa/internal/bcc"
	"github.com/snmp161/melisa/internal/ebpf"
)

type Privileges struct {
	EUID        int    `json:"euid"`
	CapEff      string `json:"cap_eff"`
	CAPBPF      bool   `json:"cap_bpf"`
	CAPPerfmon  bool   `json:"cap_perfmon"`
	CAPSysAdmin bool   `json:"cap_sys_admin"`
}

type Sysctls struct {
	UnprivilegedBPFDisabled *int `json:"unprivileged_bpf_disabled"`
	PerfEventParanoid       *int `json:"perf_event_paranoid"`
}

type Tool struct {
	Name      string `json:"name"`
	Available bool   `json:"available"`
}

type BCCCapabilities struct {
	Version      string `json:"version,omitempty"`
	VersionError string `json:"version_error,omitempty"`
	Available    bool   `json:"available"`
	Tools        []Tool `json:"tools"`
}

type NativeProgram struct {
	Name          string `json:"name"`
	ObjectFile    string `json:"object_file"`
	Embedded      bool   `json:"embedded"`
	DiskAvailable bool   `json:"disk_available"`
}

type Capabilities struct {
	Privileges     Privileges      `json:"privileges"`
	Lockdown       string          `json:"lockdown"`
	Sysctls        Sysctls         `json:"sysctls"`
	TraceFS        bool            `json:"tracefs"`
	DebugFS        bool            `json:"debugfs"`
	BTF            *ebpf.BTFInfo   `json:"btf"`
	BCC            BCCCapabilities `json:"bcc"`
	NativePrograms []NativeProgram `json:"native_programs"`
	AchievableTier int             `json:"achievable_tier"`
}

func Detect(ctx context.Context) Capabilities {
	result := Capabilities{
		Privileges: readPrivileges("/proc/self/status"),
		Lockdown:   readLockdown("/sys/kernel/security/lockdown"),
		Sysctls: Sysctls{
			UnprivilegedBPFDisabled: readInt("/proc/sys/kernel/unprivileged_bpf_disabled"),
			PerfEventParanoid:       readInt("/proc/sys/kernel/perf_event_paranoid"),
		},
		TraceFS: pathAvailable("/sys/kernel/tracing"),
		DebugFS: pathAvailable("/sys/kernel/debug"),
		BTF:     ebpf.DetectBTF(),
	}
	result.Privileges.EUID = os.Geteuid()

	executor := bcc.NewBCCExecutor(false)
	version, err := executor.Version(ctx)
	if err != nil {
		result.BCC.VersionError = err.Error()
	} else {
		result.BCC.Version = version
	}
	for name, spec := range bcc.Registry() {
		available := executor.Available(name)
		result.BCC.Tools = append(result.BCC.Tools, Tool{Name: spec.Name, Available: available})
		result.BCC.Available = result.BCC.Available || available
	}
	slices.SortFunc(result.BCC.Tools, func(a, b Tool) int { return strings.Compare(a.Name, b.Name) })

	for _, program := range ebpf.NativePrograms() {
		_, diskErr := os.Stat(program.ObjectFile)
		result.NativePrograms = append(result.NativePrograms, NativeProgram{
			Name: program.Name, ObjectFile: program.ObjectFile,
			Embedded:      len(ebpf.LoadEmbeddedObject(filepath.Base(program.ObjectFile))) > 0,
			DiskAvailable: diskErr == nil,
		})
	}
	result.AchievableTier = Evaluate(result)
	return result
}

func Evaluate(capabilities Capabilities) int {
	if capabilities.Lockdown == "confidentiality" || !bpfPrivileged(capabilities.Privileges) {
		return 1
	}
	perfAllowed := capabilities.Sysctls.PerfEventParanoid == nil ||
		*capabilities.Sysctls.PerfEventParanoid <= 2 || capabilities.Privileges.CAPPerfmon || capabilities.Privileges.CAPSysAdmin
	if capabilities.BTF != nil && capabilities.BTF.Available && capabilities.BTF.CORESupport && perfAllowed &&
		(capabilities.TraceFS || capabilities.DebugFS) && nativeAvailable(capabilities.NativePrograms) {
		return 3
	}
	if capabilities.BCC.Available {
		return 2
	}
	return 1
}

func bpfPrivileged(privileges Privileges) bool {
	return privileges.CAPSysAdmin || (privileges.CAPBPF && privileges.CAPPerfmon)
}

func nativeAvailable(programs []NativeProgram) bool {
	for _, program := range programs {
		if program.Embedded || program.DiskAvailable {
			return true
		}
	}
	return false
}

func readPrivileges(path string) Privileges {
	result := Privileges{}
	data, err := os.ReadFile(path)
	if err != nil {
		return result
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		value, ok := strings.CutPrefix(strings.TrimSpace(line), "CapEff:")
		if !ok {
			continue
		}
		result.CapEff = strings.TrimSpace(value)
		bits, err := strconv.ParseUint(result.CapEff, 16, 64)
		if err != nil {
			return result
		}
		result.CAPBPF = bits&(1<<39) != 0
		result.CAPPerfmon = bits&(1<<38) != 0
		result.CAPSysAdmin = bits&(1<<21) != 0
		break
	}
	return result
}

func readLockdown(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return "unknown"
	}
	value := strings.TrimSpace(string(data))
	for _, mode := range []string{"none", "integrity", "confidentiality"} {
		if strings.Contains(value, "["+mode+"]") || value == mode {
			return mode
		}
	}
	return "unknown"
}

func readInt(path string) *int {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	value, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		return nil
	}
	return &value
}

func pathAvailable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func FormatText(capabilities Capabilities) string {
	var output strings.Builder
	fmt.Fprintf(&output, "Achievable Tier: %d\n", capabilities.AchievableTier)
	fmt.Fprintf(&output, "EUID: %d, CapEff: %s\n", capabilities.Privileges.EUID, capabilities.Privileges.CapEff)
	fmt.Fprintf(&output, "CAP_BPF: %t, CAP_PERFMON: %t, CAP_SYS_ADMIN: %t\n",
		capabilities.Privileges.CAPBPF, capabilities.Privileges.CAPPerfmon, capabilities.Privileges.CAPSysAdmin)
	fmt.Fprintf(&output, "Lockdown: %s, tracefs: %t, debugfs: %t\n", capabilities.Lockdown, capabilities.TraceFS, capabilities.DebugFS)
	if capabilities.BTF != nil {
		fmt.Fprintf(&output, "Kernel: %s, BTF: %t, CO-RE: %t\n", capabilities.BTF.KernelVersion, capabilities.BTF.Available, capabilities.BTF.CORESupport)
	}
	fmt.Fprintf(&output, "BCC version: %s, tools available: %t\n", capabilities.BCC.Version, capabilities.BCC.Available)
	for _, program := range capabilities.NativePrograms {
		fmt.Fprintf(&output, "Native %s: embedded=%t, disk=%t\n", program.Name, program.Embedded, program.DiskAvailable)
	}
	return output.String()
}
