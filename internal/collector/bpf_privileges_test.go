package collector

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestCheckBPFAccessAt(t *testing.T) {
	tests := []struct {
		name    string
		content string
		wantErr bool
	}{
		{name: "system administrator", content: fmt.Sprintf("CapEff:\t%016x\n", capSysAdmin)},
		{name: "BPF and perfmon", content: fmt.Sprintf("CapEff:\t%016x\n", capBPF|capPerfmon)},
		{name: "BPF without perfmon", content: fmt.Sprintf("CapEff:\t%016x\n", capBPF), wantErr: true},
		{name: "no capabilities", content: "CapEff:\t0000000000000000\n", wantErr: true},
		{name: "malformed capabilities", content: "CapEff:\tnot-a-number\n", wantErr: true},
		{name: "missing capabilities", content: "Name:\tmelisa\n", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "status")
			if err := os.WriteFile(path, []byte(tt.content), 0o600); err != nil {
				t.Fatalf("write fixture: %v", err)
			}
			err := checkBPFAccessAt(path)
			if tt.wantErr != (err != nil) {
				t.Fatalf("checkBPFAccessAt error = %v, wantErr=%v", err, tt.wantErr)
			}
		})
	}
}

func TestCheckBPFAccessAtMissingFile(t *testing.T) {
	if err := checkBPFAccessAt(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("expected an error for a missing status file")
	}
}
