package readiness

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/snmp161/melisa/internal/ebpf"
)

func TestEvaluateTiers(t *testing.T) {
	ready := Capabilities{
		Privileges: Privileges{CAPSysAdmin: true},
		Lockdown:   "none",
		Sysctls:    Sysctls{PerfEventParanoid: new(1)},
		TraceFS:    true,
		BTF:        &ebpf.BTFInfo{Available: true, CORESupport: true},
		BCC:        BCCCapabilities{Available: true},
		NativePrograms: []NativeProgram{{
			Name: "tcpretrans", Embedded: true,
		}},
	}
	for _, test := range []struct {
		name   string
		mutate func(*Capabilities)
		want   int
	}{
		{name: "root native", want: 3},
		{name: "non-root", mutate: func(c *Capabilities) { c.Privileges = Privileges{} }, want: 1},
		{name: "confidentiality lockdown", mutate: func(c *Capabilities) { c.Lockdown = "confidentiality" }, want: 1},
		{name: "integrity lockdown", mutate: func(c *Capabilities) { c.Lockdown = "integrity" }, want: 3},
		{name: "BCC only", mutate: func(c *Capabilities) { c.NativePrograms = nil }, want: 2},
		{name: "no collectors above tier one", mutate: func(c *Capabilities) {
			c.NativePrograms = nil
			c.BCC.Available = false
		}, want: 1},
		{name: "privileged perf restriction", mutate: func(c *Capabilities) {
			c.Sysctls.PerfEventParanoid = new(4)
			c.Privileges = Privileges{CAPBPF: true, CAPPerfmon: true}
		}, want: 3},
		{name: "unprivileged perf restriction", mutate: func(c *Capabilities) {
			c.Sysctls.PerfEventParanoid = new(4)
			c.Privileges = Privileges{CAPBPF: true}
		}, want: 1},
		{name: "no BTF", mutate: func(c *Capabilities) { c.BTF.Available = false }, want: 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			capabilities := ready
			if test.mutate != nil {
				test.mutate(&capabilities)
			}
			if got := Evaluate(capabilities); got != test.want {
				t.Fatalf("tier = %d, want %d", got, test.want)
			}
		})
	}
}

func TestReadPrivileges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "status")
	content := "Name:\tmelisa\nCapEff:\t000000c000000000\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	privileges := readPrivileges(path)
	if !privileges.CAPBPF || !privileges.CAPPerfmon || privileges.CAPSysAdmin {
		t.Fatalf("privileges = %+v", privileges)
	}
	if privileges.CapEff != "000000c000000000" {
		t.Fatalf("CapEff = %q", privileges.CapEff)
	}
}

func TestReadLockdown(t *testing.T) {
	for _, test := range []struct{ content, want string }{
		{"[none] integrity confidentiality\n", "none"},
		{"none [integrity] confidentiality\n", "integrity"},
		{"none integrity [confidentiality]\n", "confidentiality"},
		{"missing\n", "unknown"},
	} {
		path := filepath.Join(t.TempDir(), "lockdown")
		if err := os.WriteFile(path, []byte(test.content), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := readLockdown(path); got != test.want {
			t.Errorf("readLockdown(%q) = %q, want %q", test.content, got, test.want)
		}
	}
}
