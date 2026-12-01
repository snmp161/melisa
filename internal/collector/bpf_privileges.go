package collector

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

const (
	capSysAdmin = uint64(1 << 21)
	capPerfmon  = uint64(1 << 38)
	capBPF      = uint64(1 << 39)
)

// CheckBPFAccess verifies the effective capabilities required by BPF collectors.
func CheckBPFAccess() error {
	return checkBPFAccess()
}

func checkBPFAccess() error {
	return checkBPFAccessAt("/proc/self/status")
}

func checkBPFAccessAt(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read effective capabilities: %w", err)
	}

	for line := range strings.SplitSeq(string(data), "\n") {
		value, ok := strings.CutPrefix(strings.TrimSpace(line), "CapEff:")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		capEff, err := strconv.ParseUint(value, 16, 64)
		if err != nil {
			return fmt.Errorf("parse effective capabilities %q: %w", value, err)
		}
		if capEff&capSysAdmin != 0 || capEff&(capBPF|capPerfmon) == capBPF|capPerfmon {
			return nil
		}
		return fmt.Errorf("CAP_SYS_ADMIN or CAP_BPF+CAP_PERFMON required (CapEff=%s)", value)
	}

	return fmt.Errorf("CapEff not found in %s", path)
}
