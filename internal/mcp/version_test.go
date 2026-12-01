package mcp

import "testing"

func TestServerKeepsOwnVersion(t *testing.T) {
	first := NewServer("first")
	second := NewServer("second")
	if first.version != "first" || second.version != "second" {
		t.Fatalf("server versions = %q, %q", first.version, second.version)
	}
}
