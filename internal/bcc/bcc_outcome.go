package bcc

import (
	"fmt"
	"slices"
	"strings"

	"github.com/snmp161/melisa/internal/executor"
)

const maxToolErrorLength = 300

func classifyToolFailure(raw *executor.RawOutput) string {
	if raw == nil {
		return "tool failed without output"
	}

	arguments := []string{
		"usage:", "unrecognized arguments", "error: argument", "no such disk",
		"invalid argument", "unknown option",
	}
	permissions := []string{
		"permission denied", "permissionerror", "operation not permitted", "requires root",
		"need root", "cap_bpf", "cap_sys_admin", "rlimit_memlock",
	}
	bpf := []string{
		"failed to compile bpf", "failed to load bpf", "failed to attach bpf",
		"bpf_load", "libbpf:", "bpf compilation", "bpf linker",
	}

	switch {
	case containsAnyFold(raw.Stderr, arguments):
		return boundedToolError("argument error: " + matchingLine(raw.Stderr, arguments))
	case containsAnyFold(raw.Stderr, permissions):
		return boundedToolError("permission error: " + matchingLine(raw.Stderr, permissions))
	case containsAnyFold(raw.Stderr, bpf):
		return boundedToolError("BPF compile/load failure: " + matchingLine(raw.Stderr, bpf))
	case strings.Contains(raw.Stderr, "Traceback"):
		return boundedToolError("Python exception: " + lastOutputLine(raw.Stderr))
	default:
		detail := lastOutputLine(raw.Stderr)
		if detail == "" {
			return fmt.Sprintf("tool exited with code %d without an error message", raw.ExitCode)
		}
		return boundedToolError(fmt.Sprintf("tool exited with code %d: %s", raw.ExitCode, detail))
	}
}

func containsAnyFold(output string, patterns []string) bool {
	return matchingLine(output, patterns) != ""
}

func matchingLine(output string, patterns []string) string {
	for line := range strings.SplitSeq(output, "\n") {
		lower := strings.ToLower(line)
		for _, pattern := range patterns {
			if strings.Contains(lower, pattern) {
				return singleLine(line)
			}
		}
	}
	return ""
}

func lastOutputLine(output string) string {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	for _, line := range slices.Backward(lines) {
		if line := singleLine(line); line != "" {
			return line
		}
	}
	return ""
}

func boundedToolError(message string) string {
	message = singleLine(message)
	runes := []rune(message)
	if len(runes) > maxToolErrorLength {
		return string(runes[:maxToolErrorLength-1]) + "…"
	}
	return message
}

func singleLine(value string) string {
	return strings.Join(strings.Fields(strings.ToValidUTF8(value, "�")), " ")
}
