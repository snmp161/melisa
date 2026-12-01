package collector

import "github.com/snmp161/melisa/internal/procfs"

type sourceErrors []string

func (e *sourceErrors) add(err error) {
	if err != nil {
		*e = append(*e, err.Error())
	}
}

func setSysctlInt(procRoot, path string, destination *int, resultErrors *sourceErrors) {
	value, err := procfs.ReadSysctlInt(procRoot, path)
	if err == nil {
		*destination = value
	}
	resultErrors.add(err)
}

func setSysctlInt64(procRoot, path string, destination *int64, resultErrors *sourceErrors) {
	value, err := procfs.ReadSysctlInt64(procRoot, path)
	if err == nil {
		*destination = value
	}
	resultErrors.add(err)
}

func setSysctlString(procRoot, path string, destination *string, resultErrors *sourceErrors) {
	value, err := procfs.ReadSysctlString(procRoot, path)
	if err == nil {
		*destination = value
	}
	resultErrors.add(err)
}
