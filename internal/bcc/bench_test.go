package bcc

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func BenchmarkParseHistogram(b *testing.B) {
	raw := readBenchdata(b, "biolatency.txt")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = ParseHistogram(raw, "block_io_latency", "us")
	}
}

func BenchmarkParsePerDiskHistogram(b *testing.B) {
	raw := readBenchdata(b, "biolatency_per_disk.txt")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = ParsePerDiskHistogram(raw, "us")
	}
}

func BenchmarkParseTabularEvents(b *testing.B) {
	raw := readBenchdata(b, "tcpconnlat.txt")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, _ = ParseTabularEventsForTool(toolTCPConnlat, raw, 1000)
	}
}

func BenchmarkParseTabularEventsLarge(b *testing.B) {
	var input strings.Builder
	input.WriteString("PID COMM DADDR DPORT LAT(ms)\n")
	for i := range 1000 {
		fmt.Fprintf(&input, "%d curl 10.0.0.%d 443 %.1f\n", 1000+i, i%256, float64(i)*0.1)
	}
	raw := input.String()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, _ = ParseTabularEventsForTool(toolTCPConnlat, raw, 1000)
	}
}

func BenchmarkParseFoldedStacks(b *testing.B) {
	raw := readBenchdata(b, "profile_folded.txt")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = ParseFoldedStacks(raw, "on-cpu")
	}
}

func BenchmarkParseFoldedStacksLarge(b *testing.B) {
	var input strings.Builder
	for i := range 500 {
		fmt.Fprintf(&input, "main;func_%d;subfunc_%d %d\n", i%50, i%10, 100+i)
	}
	raw := input.String()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = ParseFoldedStacks(raw, "on-cpu")
	}
}

func readBenchdata(b *testing.B, name string) string {
	b.Helper()
	path := testdataPath(name)
	// #nosec G304 -- the path comes from a fixed benchmark fixture name.
	data, err := os.ReadFile(path)
	if err != nil {
		b.Fatalf("read testdata %s: %v", name, err)
	}
	return string(data)
}
