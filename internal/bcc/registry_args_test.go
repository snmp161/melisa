package bcc

import (
	"slices"
	"testing"
	"time"
)

func TestDeclarativeRegistryArguments(t *testing.T) {
	tests := []struct {
		tool string
		want []string
	}{
		{tool: "runqlat", want: []string{"-m", "10", "1"}},
		{tool: "biolatency", want: []string{"-D", "10", "1"}},
		{tool: "biosnoop", want: []string{"-d", "10"}},
		{tool: "ext4slower", want: []string{"1", "10"}},
		{tool: "tcpconnlat", want: nil},
		{tool: "profile", want: []string{"-af", "10"}},
		{tool: "offcputime", want: []string{"-fK", "10"}},
		{tool: "funccount", want: []string{"-d", "10", "tcp_*"}},
		{tool: "runqslower", want: []string{"10000", "10"}},
		{tool: "memleak", want: []string{"-a", "10"}},
		{tool: "tcprtt", want: []string{"10"}},
	}
	for _, test := range tests {
		t.Run(test.tool, func(t *testing.T) {
			spec := Registry()[test.tool]
			before := slices.Clone(spec.Args)
			args := spec.BuildArgs(10 * time.Second)
			if !slices.Equal(args, test.want) {
				t.Fatalf("args = %v, want %v", args, test.want)
			}
			if len(args) > 0 {
				args[0] = "changed"
			}
			if !slices.Equal(spec.Args, before) {
				t.Fatalf("BuildArgs mutated template: got %v, want %v", spec.Args, before)
			}
			for _, arg := range spec.BuildArgs(500 * time.Millisecond) {
				if arg == durationArgument {
					t.Fatal("duration placeholder was not substituted")
				}
			}
		})
	}
}
