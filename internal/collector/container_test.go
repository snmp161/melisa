package collector

import (
	"context"
	"github.com/snmp161/melisa/internal/report"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// ---------- Category (regression for bug #2) ----------

// TestContainerCategory verifies that ContainerCollector.Category() returns
// "container". This is a regression test for bug #2 where the category was
// incorrectly returning a different value.
func TestContainerCategory(t *testing.T) {
	c := NewContainerCollector("/proc", "/sys")
	got := c.Category()
	if got != "container" {
		t.Errorf("Category() = %q, want %q (regression: bug #2)", got, "container")
	}
}

func TestContainerName(t *testing.T) {
	c := NewContainerCollector("/proc", "/sys")
	if got := c.Name(); got != "container_info" {
		t.Errorf("Name() = %q, want %q", got, "container_info")
	}
}

func TestContainerAvailability(t *testing.T) {
	c := NewContainerCollector("/proc", "/sys")
	avail := c.Available()
	if avail.Tier != 1 {
		t.Errorf("Available().Tier = %d, want 1", avail.Tier)
	}
}

// ---------- detectRuntime ----------

// TestDetectRuntimeNone verifies that in a non-container environment
// (no /.dockerenv, no kubernetes service account, no container patterns
// in /proc/1/cgroup) the runtime is reported as "none".
func TestDetectRuntimeNone(t *testing.T) {
	// testdata/proc/1/cgroup contains "0::/" which has no container patterns.
	c := NewContainerCollector("../../testdata/proc", "../../testdata/sys")
	got := c.detectRuntime()
	if got != "none" {
		t.Errorf("detectRuntime() = %q, want %q", got, "none")
	}
}

func TestDetectRuntimeMissingCgroup(t *testing.T) {
	// Point at a non-existent procRoot so /proc/1/cgroup cannot be read.
	c := NewContainerCollector("/nonexistent/proc", "/nonexistent/sys")
	got := c.detectRuntime()
	// Without /.dockerenv or kubernetes service account on the test host,
	// and with an unreadable cgroup file, expect "none".
	if got != "none" {
		t.Errorf("detectRuntime() with missing files = %q, want %q", got, "none")
	}
}

// ---------- detectCgroupVersion ----------

// TestDetectCgroupVersionNone verifies that when neither cgroup v1 nor v2
// directories exist, the version is 0.
func TestDetectCgroupVersionNone(t *testing.T) {
	// Point sysRoot at a directory with no fs/cgroup hierarchy.
	c := NewContainerCollector("../../testdata/proc", "/nonexistent/sys")
	got := c.detectCgroupVersion()
	if got != 0 {
		t.Errorf("detectCgroupVersion() = %d, want 0", got)
	}
}

// ---------- readCgroupPath ----------

// TestReadCgroupPath reads testdata/proc/1/cgroup which contains "0::/"
// and expects "/" as the cgroup path (the third colon-separated field).
func TestReadCgroupPath(t *testing.T) {
	c := NewContainerCollector("../../testdata/proc", "../../testdata/sys")
	got := c.readCgroupPath()
	if got != "/" {
		t.Errorf("readCgroupPath() = %q, want %q", got, "/")
	}
}

func TestReadCgroupPathMissing(t *testing.T) {
	c := NewContainerCollector("/nonexistent/proc", "/nonexistent/sys")
	got := c.readCgroupPath()
	if got != "" {
		t.Errorf("readCgroupPath() with missing file = %q, want empty", got)
	}
}

// ---------- extractContainerID ----------

func TestExtractContainerID(t *testing.T) {
	// A valid 64-char hex ID used across test cases.
	hexID := strings.Repeat("a1b2c3d4", 8) // 64 chars

	tests := []struct {
		name       string
		cgroupPath string
		want       string
	}{
		{
			name:       "docker_direct",
			cgroupPath: "/docker/" + hexID,
			want:       hexID,
		},
		{
			name:       "docker_scope_format",
			cgroupPath: "/system.slice/docker-" + hexID + ".scope",
			want:       hexID,
		},
		{
			name:       "kubernetes_pod",
			cgroupPath: "/kubepods/poduid/" + hexID,
			want:       hexID,
		},
		{
			name:       "root_cgroup",
			cgroupPath: "/",
			want:       "",
		},
		{
			name:       "empty_path",
			cgroupPath: "",
			want:       "",
		},
		{
			name:       "non_hex_64chars",
			cgroupPath: "/docker/" + strings.Repeat("z", 64),
			want:       "",
		},
		{
			name:       "short_hex_id",
			cgroupPath: "/docker/abc123",
			want:       "",
		},
	}

	c := NewContainerCollector("../../testdata/proc", "../../testdata/sys")

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := c.extractContainerID(tt.cgroupPath)
			if got != tt.want {
				t.Errorf("extractContainerID(%q) = %q, want %q", tt.cgroupPath, got, tt.want)
			}
		})
	}
}

// ---------- isHex helper ----------

func TestIsHex(t *testing.T) {
	tests := []struct {
		input string
		want  bool
	}{
		{"0123456789abcdef", true},
		{"ABCDEF", true},
		{"aAbBcCdDeEfF", true},
		{"", true}, // vacuously true, but not a valid container ID (length != 64)
		{"xyz", false},
		{"0123g", false},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := isHex(tt.input)
			if got != tt.want {
				t.Errorf("isHex(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

// ---------- target cgroup (--cgroup) ----------

func TestContainerCollectTargetCgroup(t *testing.T) {
	const target = "/system.slice/app.service"
	tests := []struct {
		name    string
		dirs    []string // created under sysRoot/fs/cgroup
		files   []string // created under sysRoot/fs/cgroup
		wantErr bool
	}{
		{name: "v2 target exists", files: []string{"cgroup.controllers"}, dirs: []string{target}},
		{name: "v2 target missing", files: []string{"cgroup.controllers"}, wantErr: true},
		{name: "v1 target exists", dirs: []string{"cpu" + target, "memory" + target}},
		{name: "v1 target missing in memory hierarchy", dirs: []string{"cpu" + target}, wantErr: true},
		{name: "no cgroup filesystem", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sysRoot := t.TempDir()
			base := filepath.Join(sysRoot, "fs", "cgroup")
			if err := os.MkdirAll(base, 0o755); err != nil {
				t.Fatal(err)
			}
			for _, d := range tt.dirs {
				if err := os.MkdirAll(filepath.Join(base, d), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			for _, f := range tt.files {
				if err := os.WriteFile(filepath.Join(base, f), nil, 0o644); err != nil {
					t.Fatal(err)
				}
			}

			c := NewContainerCollector(t.TempDir(), sysRoot)
			cfg := CollectConfig{TargetCgroups: []string{target}}
			result, err := c.Collect(context.Background(), cfg)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("Collect: want error for a missing target cgroup, got %+v", result)
				}
				return
			}
			if err != nil {
				t.Fatalf("Collect: %v", err)
			}
		})
	}
}

func TestContainerCollectThrottlingWindow(t *testing.T) {
	procRoot := t.TempDir()
	sysRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(procRoot, "1"), 0o700); err != nil {
		t.Fatalf("mkdir proc: %v", err)
	}
	if err := os.WriteFile(filepath.Join(procRoot, "1", "cgroup"), []byte("0::/docker/fixture\n"), 0o600); err != nil {
		t.Fatalf("write cgroup: %v", err)
	}
	cgroupDir := filepath.Join(sysRoot, "fs", "cgroup")
	if err := os.MkdirAll(cgroupDir, 0o700); err != nil {
		t.Fatalf("mkdir cgroup: %v", err)
	}
	if err := os.WriteFile(filepath.Join(cgroupDir, "cgroup.controllers"), []byte("cpu memory\n"), 0o600); err != nil {
		t.Fatalf("write controllers: %v", err)
	}
	if err := os.WriteFile(filepath.Join(cgroupDir, "cpu.max"), []byte("1 2\n"), 0o600); err != nil {
		t.Fatalf("write cpu.max: %v", err)
	}
	statPath := filepath.Join(cgroupDir, "cpu.stat")
	first := "nr_periods 100\nnr_throttled 25\nthrottled_usec 500000\n"
	second := "nr_periods 200\nnr_throttled 50\nthrottled_usec 1000000\n"
	if err := os.WriteFile(statPath, []byte(first), 0o600); err != nil {
		t.Fatalf("write first cpu.stat: %v", err)
	}
	updateDone := make(chan error, 1)
	time.AfterFunc(20*time.Millisecond, func() {
		updateDone <- os.WriteFile(statPath, []byte(second), 0o600)
	})

	cfg := DefaultConfig()
	cfg.SampleInterval = 100 * time.Millisecond
	result, err := NewContainerCollector(procRoot, sysRoot).Collect(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if err := <-updateDone; err != nil {
		t.Fatalf("write second cpu.stat: %v", err)
	}
	data, ok := result.Data.(*report.ContainerData)
	if !ok {
		t.Fatalf("data type = %T", result.Data)
	}
	if data.CPUPeriodsDelta != 100 || data.CPUThrottledPeriodsDelta != 25 || data.CPUThrottledTimeDelta != 500000 {
		t.Errorf("window deltas = %+v", data)
	}
	if data.CPUPeriods != 200 || data.CPUThrottledPeriods != 50 {
		t.Errorf("cumulative counters = %+v", data)
	}
	if data.CPUWindowSeconds != 0.1 {
		t.Errorf("window seconds = %v", data.CPUWindowSeconds)
	}
}
