package bcc

import "testing"

func TestRegistryReturnsIndependentSpecifications(t *testing.T) {
	first := Registry()
	original := first["profile"]
	originalCategory := original.Category
	originalArg := original.Args[0]
	original.Category = "mutated"
	original.Args[0] = "mutated"
	delete(first, "profile")

	second := Registry()
	if second["profile"] == nil || second["profile"].Category != originalCategory {
		t.Fatalf("registry specification was mutated: %+v", second["profile"])
	}
	if second["profile"].Args[0] != originalArg {
		t.Fatalf("registry args were mutated: %v", second["profile"].Args)
	}
}
