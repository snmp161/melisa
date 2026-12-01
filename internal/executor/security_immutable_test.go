package executor

import "testing"

func TestAllowedBinaryPathsReturnsIndependentSlice(t *testing.T) {
	paths := AllowedBinaryPaths()
	original := paths[0]
	paths[0] = "/tmp/untrusted"
	if got := AllowedBinaryPaths()[0]; got != original {
		t.Fatalf("default path mutated to %q", got)
	}
}
