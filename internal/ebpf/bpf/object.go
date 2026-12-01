package bpf

import (
	"path/filepath"
	"runtime"
)

// ObjectFile returns the on-disk fallback path for the current architecture.
func ObjectFile() string {
	switch runtime.GOARCH {
	case "amd64":
		return filepath.Join("internal", "ebpf", "bpf", "tcpretrans_x86_bpfel.o")
	case "arm64":
		return filepath.Join("internal", "ebpf", "bpf", "tcpretrans_arm64_bpfel.o")
	default:
		return ""
	}
}
