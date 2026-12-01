package collector

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNormalizeCgroupPath(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{name: "relative", input: "system.slice/nginx.service", want: "/system.slice/nginx.service"},
		{name: "relative with leading slash", input: "/system.slice/nginx.service", want: "/system.slice/nginx.service"},
		{name: "trailing slash", input: "/system.slice/nginx.service/", want: "/system.slice/nginx.service"},
		{name: "absolute v2", input: "/sys/fs/cgroup/system.slice/nginx.service", want: "/system.slice/nginx.service"},
		{name: "absolute v1 cpu", input: "/sys/fs/cgroup/cpu/system.slice/nginx.service", want: "/system.slice/nginx.service"},
		{name: "absolute v1 memory", input: "/sys/fs/cgroup/memory/system.slice/nginx.service", want: "/system.slice/nginx.service"},
		{name: "absolute v1 combined", input: "/sys/fs/cgroup/cpu,cpuacct/system.slice/nginx.service", want: "/system.slice/nginx.service"},
		{name: "root", input: "/", want: "/"},
		{name: "mount root", input: "/sys/fs/cgroup/", want: "/"},
		{name: "parent relative", input: "../etc", wantErr: true},
		{name: "parent absolute", input: "/sys/fs/cgroup/../etc", wantErr: true},
		{name: "parent inside", input: "system.slice/../../etc", wantErr: true},
		{name: "outside mount", input: "/etc/passwd", wantErr: true},
		{name: "empty", input: "", wantErr: true},
		{name: "NUL", input: "bad\x00path", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NormalizeCgroupPath(tt.input)
			if tt.wantErr != (err != nil) {
				t.Fatalf("NormalizeCgroupPath error = %v, wantErr=%v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("NormalizeCgroupPath = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCgroupPathMatches(t *testing.T) {
	tests := []struct {
		candidate string
		target    string
		want      bool
	}{
		{candidate: "/system.slice/app", target: "/system.slice/app", want: true},
		{candidate: "/system.slice/app/worker", target: "/system.slice/app", want: true},
		{candidate: "/system.slice/app-worker.service", target: "/system.slice/app", want: false},
		{candidate: "/system.slice/app", target: "/system.slice/app/", want: true},
		{candidate: "/system.slice/app", target: "/", want: true},
	}
	for _, tt := range tests {
		if got := cgroupPathMatches(tt.candidate, tt.target); got != tt.want {
			t.Errorf("cgroupPathMatches(%q, %q) = %v, want %v", tt.candidate, tt.target, got, tt.want)
		}
	}
}

func TestPIDInCgroupsUsesPathBoundaries(t *testing.T) {
	procRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(procRoot, "100"), 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	content := "0::/system.slice/app-worker.service\n1:cpu:/system.slice/app\n"
	if err := os.WriteFile(filepath.Join(procRoot, "100", "cgroup"), []byte(content), 0o600); err != nil {
		t.Fatalf("write cgroup: %v", err)
	}
	collector := NewProcessCollector(procRoot)
	if !collector.pidInCgroups(100, []string{"/system.slice/app"}) {
		t.Fatal("exact or descendant cgroup was not matched")
	}
	if collector.pidInCgroups(100, []string{"/system.slice/app-worker"}) {
		t.Fatal("shared-prefix sibling was matched")
	}
}
