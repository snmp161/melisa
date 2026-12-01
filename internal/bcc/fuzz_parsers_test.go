package bcc

import (
	"encoding/json"
	"os"
	"testing"
)

const fuzzInputLimit = 32 * 1024

func addFuzzSeed(f *testing.F, name string) {
	f.Helper()
	data, err := os.ReadFile(testdataPath(name))
	if err != nil {
		f.Fatalf("read fuzz seed %s: %v", name, err)
	}
	f.Add(data)
}

func marshalFuzzResult(t *testing.T, value any, err error) {
	t.Helper()
	if err != nil {
		return
	}
	if _, err := json.Marshal(value); err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
}

func FuzzHistogramParsers(f *testing.F) {
	f.Add([]byte("usecs : count distribution\n0 -> 1 : 2 |*|\n"))
	addFuzzSeed(f, "biolatency.txt")
	addFuzzSeed(f, "biolatency_per_disk.txt")
	addFuzzSeed(f, "runqlat_ubuntu2404.txt")
	f.Add([]byte("Tracing block device I/O... Hit Ctrl-C to end.\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > fuzzInputLimit {
			t.Skip()
		}
		raw := string(data)
		variant := 0
		if len(data) > 0 {
			variant = int(data[0]) % 5
		}
		switch variant {
		case 0:
			hist, err := ParseHistogram(raw, "latency", "us")
			marshalFuzzResult(t, hist, err)
		case 1:
			result, err := ParseHistogramResult(raw, "test", "cpu", "latency", "us")
			marshalFuzzResult(t, result, err)
		case 2:
			hists, err := ParsePerDiskHistogram(raw, "us")
			marshalFuzzResult(t, hists, err)
		case 3:
			result, err := ParseRunqlat(raw)
			marshalFuzzResult(t, result, err)
		case 4:
			result, err := ParseBiolatency(raw)
			marshalFuzzResult(t, result, err)
		}
		result, err := ParseTcprtt(raw)
		marshalFuzzResult(t, result, err)
	})
}

func FuzzTabularParsers(f *testing.F) {
	f.Add([]byte("TIME COMM PID FD ERR PATH\n12:00 curl 123 4 0 /tmp/file\n"))
	addFuzzSeed(f, "tcpconnlat.txt")
	addFuzzSeed(f, "biosnoop.txt")
	addFuzzSeed(f, "cachestat.txt")
	f.Add([]byte("nan inf Infinity\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > fuzzInputLimit {
			t.Skip()
		}
		raw := string(data)
		variant := 0
		if len(data) > 0 {
			variant = int(data[0]) % 6
		}
		switch variant {
		case 0:
			result, err := ParseTcpconnlat(raw, 25)
			marshalFuzzResult(t, result, err)
		case 1:
			result, err := ParseTcpretrans(raw, 25)
			marshalFuzzResult(t, result, err)
		case 2:
			result, err := ParseGethostlatency(raw, 25)
			marshalFuzzResult(t, result, err)
		case 3:
			result, err := ParseBiosnoop(raw, 25)
			marshalFuzzResult(t, result, err)
		case 4:
			result, err := ParseTcpdrop(raw, 25)
			marshalFuzzResult(t, result, err)
		case 5:
			result, err := ParseCachestat(raw, 1000)
			marshalFuzzResult(t, result, err)
		}
		result, err := ParseExecsnoop(raw, 25)
		marshalFuzzResult(t, result, err)
	})
}

func FuzzStackParsers(f *testing.F) {
	f.Add([]byte("main;work 42\n"))
	addFuzzSeed(f, "profile_folded.txt")
	f.Add([]byte("not a stack\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > fuzzInputLimit {
			t.Skip()
		}
		raw := string(data)
		variant := 0
		if len(data) > 0 {
			variant = int(data[0]) % 4
		}
		switch variant {
		case 0:
			stacks, err := ParseFoldedStacks(raw, "on-cpu")
			marshalFuzzResult(t, stacks, err)
		case 1:
			result, err := ParseProfileStacks(raw)
			marshalFuzzResult(t, result, err)
		case 2:
			result, err := ParseOffcputime(raw)
			marshalFuzzResult(t, result, err)
		case 3:
			stacks, err := extractInlineStacks(raw)
			marshalFuzzResult(t, stacks, err)
		}
	})
}

func FuzzPerToolParsers(f *testing.F) {
	f.Add([]byte("PID COMM\n1234 Web Content\n"))
	f.Add([]byte("PCOMM PID PPID RET ARGS\nWeb Content 123 1 0 /bin/echo hello world\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > fuzzInputLimit {
			t.Skip()
		}
		for name := range Registry() {
			events, truncated, err := ParseTabularEventsForTool(name, string(data), 25)
			if len(events) > 25 || (truncated && len(events) > 25) {
				t.Fatalf("invalid event bound for %s", name)
			}
			marshalFuzzResult(t, events, err)
		}
	})
}
