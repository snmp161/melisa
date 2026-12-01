package bcc

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestOpensnoopVariableCommAndRestOfLine(t *testing.T) {
	raw := "PID COMM FD ERR PATH\n1234 Web Content 6 0 /tmp/a b.json\n"
	events, truncated, err := ParseTabularEventsForTool("opensnoop", raw, 10)
	if err != nil {
		t.Fatalf("ParseTabularEventsForTool: %v", err)
	}
	if truncated || len(events) != 1 {
		t.Fatalf("events = %v, truncated = %v", events, truncated)
	}
	event := events[0]
	if event.Comm != "Web Content" {
		t.Errorf("comm = %q", event.Comm)
	}
	if event.Details["fd"] != int64(6) || event.Details["err"] != int64(0) {
		t.Errorf("fd/err = %+v", event.Details)
	}
	if event.Details["path"] != "/tmp/a b.json" {
		t.Errorf("path = %q", event.Details["path"])
	}
}

func TestExecsnoopVariablePcommAndArgs(t *testing.T) {
	raw := "PCOMM PID PPID RET ARGS\nWeb Content 123 1 0 /bin/echo hello world\n"
	events, _, err := ParseTabularEventsForTool("execsnoop", raw, 10)
	if err != nil {
		t.Fatalf("ParseTabularEventsForTool: %v", err)
	}
	event := events[0]
	if event.Comm != "Web Content" {
		t.Errorf("comm = %q", event.Comm)
	}
	if event.PID != 123 || event.Details["ppid"] != int64(1) || event.Details["ret"] != int64(0) {
		t.Errorf("numeric fields = %+v", event)
	}
	if event.Details["args"] != "/bin/echo hello world" {
		t.Errorf("args = %q", event.Details["args"])
	}
}

func TestSlowerVariableCommAndFilename(t *testing.T) {
	raw := "TIME COMM PID T BYTES OFF_KB LAT(ms) FILENAME\n08:36:14 Web Content 1095 W 950 22060 25.33 overlay two/log file\n"
	events, _, err := ParseTabularEventsForTool("ext4slower", raw, 10)
	if err != nil {
		t.Fatalf("ParseTabularEventsForTool: %v", err)
	}
	event := events[0]
	if event.Comm != "Web Content" {
		t.Errorf("comm = %q", event.Comm)
	}
	if event.Details["filename"] != "overlay two/log file" {
		t.Errorf("filename = %q", event.Details["filename"])
	}
	if event.Details["lat(ms)"] != 25.33 {
		t.Errorf("latency = %v", event.Details["lat(ms)"])
	}
}

func TestTabularIntegerPrecision(t *testing.T) {
	raw := "INODE PID\n9007199254740993 42\n"
	events, _, err := ParseTabularEventsForTool("opensnoop", raw, 10)
	if err != nil {
		t.Fatalf("ParseTabularEventsForTool: %v", err)
	}
	if got := events[0].Details["inode"]; got != int64(9007199254740993) {
		t.Fatalf("inode = %#v", got)
	}
	if _, err := json.Marshal(events); err != nil {
		t.Fatalf("marshal: %v", err)
	}
}

func TestTabularRejectsTruncatedAndMalformedRows(t *testing.T) {
	for _, tt := range []struct {
		name string
		raw  string
		want string
	}{
		{name: "trailing fields", raw: "PID COMM\n1234 curl extra\n", want: "trailing fields"},
		{name: "missing fields", raw: "PID COMM FD ERR PATH\n1234 curl 6\n", want: "missing"},
		{name: "bad integer", raw: "PID COMM\nnot-a-pid curl\n", want: "parse PID"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if _, _, err := ParseTabularEventsForTool("opensnoop", tt.raw, 10); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want substring %q", err, tt.want)
			}
		})
	}
}

func TestTabularNoDataIsNotMalformed(t *testing.T) {
	events, truncated, err := ParseTabularEventsForTool("opensnoop", "Tracing opens... Hit Ctrl-C to end.\n", 10)
	if err != nil || truncated || len(events) != 0 {
		t.Fatalf("events = %v, truncated = %v, err = %v", events, truncated, err)
	}
}

func TestAllTabularRegistryToolsUseSpecification(t *testing.T) {
	for _, tool := range []string{
		"ext4slower", "fileslower", "tcpstates", "opensnoop", "killsnoop", "threadsnoop",
		"syncsnoop", "exitsnoop", "statsnoop", "capable", "filelife", "mountsnoop",
		"btrfsslower", "xfsslower", "nfsslower", "zfsslower", "mdflush", "runqslower",
		"cpufreq", "cpuunclaimed", "tcpconnect", "tcpaccept", "tcplife", "udpconnect",
		"sofdsnoop", "sockstat", "skbdrop", "oomkill", "shmsnoop", "drsnoop", "numamove",
		"llcstat", "biotop", "slabratetop", "vfsstat", "syscount", "funccount", "memleak",
	} {
		t.Run(tool, func(t *testing.T) {
			if _, _, err := ParseTabularEventsForTool(tool, "PID COMM\n1234 curl\n", 10); err != nil {
				t.Fatalf("specification rejected simple row: %v", err)
			}
		})
	}
}
