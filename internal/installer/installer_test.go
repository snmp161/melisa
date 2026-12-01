package installer

import (
	"slices"
	"testing"
)

func TestParseOSRelease(t *testing.T) {
	tests := []struct {
		name        string
		content     string
		wantID      string
		wantManager string
		wantErr     bool
	}{
		{name: "ubuntu", content: "ID=ubuntu\nVERSION_ID=\"24.04\"\n", wantID: "ubuntu", wantManager: "apt"},
		{name: "debian", content: "ID=debian\nVERSION_ID=\"12\"\n", wantID: "debian", wantManager: "apt"},
		{name: "fedora", content: "ID=fedora\nVERSION_ID=\"42\"\n", wantID: "fedora", wantManager: "dnf"},
		{name: "rocky", content: "ID=rocky\nVERSION_ID=\"9\"\n", wantID: "rocky", wantManager: "yum"},
		{name: "arch", content: "ID=arch\n", wantID: "arch", wantManager: "pacman"},
		{name: "suse", content: "ID=opensuse\nVERSION_ID=\"15.6\"\n", wantID: "opensuse", wantManager: "zypper"},
		{name: "unsupported", content: "ID=unknown\n", wantErr: true},
		{name: "missing ID", content: "VERSION_ID=\"1\"\n", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			info, err := parseOSRelease([]byte(tt.content))
			if tt.wantErr != (err != nil) {
				t.Fatalf("error = %v, wantErr=%v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if info.ID != tt.wantID || info.PkgManager != tt.wantManager {
				t.Fatalf("info = %+v", info)
			}
		})
	}
}

func TestBuildPackageStepsUsesInjectedKernel(t *testing.T) {
	steps := buildPackageSteps(&DistroInfo{ID: "debian", PkgManager: "apt"}, "6.1.0-fixture")
	if len(steps) == 0 {
		t.Fatal("no package steps")
	}
	headers := steps[0].Packages["apt"]
	if !slices.Equal(headers, []string{"linux-headers-6.1.0-fixture", "linux-headers-amd64"}) {
		t.Fatalf("headers = %v", headers)
	}
	if got := steps[1].Packages["apt"]; !slices.Contains(got, "bpfcc-tools") {
		t.Fatalf("BCC packages = %v", got)
	}

	steps = buildPackageSteps(&DistroInfo{ID: "fedora", PkgManager: "dnf"}, "6.1.0-fixture")
	if got := steps[1].Packages["dnf"]; !slices.Contains(got, "bcc-tools") {
		t.Fatalf("dnf BCC packages = %v", got)
	}
}
