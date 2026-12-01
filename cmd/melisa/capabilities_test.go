package main

import "testing"

func TestCLICapabilitiesJSONAndRequiredTier(t *testing.T) {
	cmd, captures := newTestRootCmd()
	cmd.SetArgs([]string{"capabilities", "--json", "--require-tier", "2"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if captures.capabilitiesCalls != 1 || !captures.capabilitiesJSON || captures.requireTier != 2 {
		t.Fatalf("capabilities call = count:%d json:%v tier:%d", captures.capabilitiesCalls, captures.capabilitiesJSON, captures.requireTier)
	}
}

func TestCLIRejectsInvalidRequiredTier(t *testing.T) {
	cmd, captures := newTestRootCmd()
	cmd.SetArgs([]string{"capabilities", "--require-tier", "4"})
	if err := cmd.Execute(); err == nil {
		t.Fatal("invalid tier was accepted")
	}
	if captures.capabilitiesCalls != 0 {
		t.Fatal("capabilities detection ran with an invalid tier")
	}
}
