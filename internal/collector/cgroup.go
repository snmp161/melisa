package collector

import (
	"fmt"
	"path"
	"slices"
	"strings"
)

const cgroupMount = "/sys/fs/cgroup/"

// NormalizeCgroupPath converts relative and absolute v1/v2 paths to the
// slash-prefixed path relative to the cgroup mount.
func NormalizeCgroupPath(input string) (string, error) {
	if input == "" || strings.ContainsRune(input, 0) {
		return "", fmt.Errorf("cgroup path is empty or contains NUL")
	}
	if slices.Contains(strings.Split(input, "/"), "..") {
		return "", fmt.Errorf("cgroup path %q contains a parent-directory component", input)
	}

	cleaned := path.Clean(input)
	if cleaned == cgroupMount || cleaned == strings.TrimSuffix(cgroupMount, "/") {
		return "/", nil
	}
	if !path.IsAbs(cleaned) {
		return "/" + strings.Trim(cleaned, "/"), nil
	}
	if !strings.HasPrefix(cleaned, cgroupMount) {
		first := strings.TrimPrefix(cleaned, "/")
		first, _, _ = strings.Cut(first, "/")
		if isOSRoot(first) {
			return "", fmt.Errorf("cgroup path %q is outside %s", input, cgroupMount)
		}
		return "/" + strings.Trim(cleaned, "/"), nil
	}

	relative := strings.TrimPrefix(cleaned, cgroupMount)
	components := strings.Split(relative, "/")
	if len(components) > 0 && isV1Controller(components[0]) {
		components = components[1:]
	}
	return "/" + strings.Join(components, "/"), nil
}

func isOSRoot(component string) bool {
	switch component {
	case "bin", "boot", "dev", "etc", "home", "lib", "lib64", "media", "mnt", "opt",
		"proc", "root", "run", "sbin", "srv", "sys", "tmp", "usr", "var":
		return true
	default:
		return false
	}
}

func isV1Controller(component string) bool {
	switch component {
	case "cpu", "cpuacct", "cpu,cpuacct", "memory", "cpuset", "devices", "blkio",
		"net_cls", "net_prio", "pids", "freezer", "hugetlb", "perf_event", "schedtune":
		return true
	default:
		return false
	}
}

func cgroupPathMatches(candidate, target string) bool {
	candidate = path.Clean(candidate)
	target = path.Clean(target)
	if candidate == target {
		return true
	}
	if target == "/" {
		return strings.HasPrefix(candidate, "/")
	}
	return strings.HasPrefix(candidate, target+"/")
}
