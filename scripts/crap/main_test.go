package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAnalyzeFileComputesComplexityAndCoverage(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "sample.go")
	source := `package sample
func covered(x int) int {
	if x > 0 {
		return 1
	}
	for i := 0; i < 3; i++ {
	}
	return 0
}
func uncovered() {}
`
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	coverage := map[string][]statementRange{
		"example/sample.go": {{start: 2, end: 9, statements: 3, count: 1}},
	}
	var functions []functionInfo
	if err := analyzeFile(path, "example", root, coverage, &functions); err != nil {
		t.Fatalf("analyzeFile: %v", err)
	}
	if len(functions) != 2 {
		t.Fatalf("functions = %d, want 2", len(functions))
	}
	if functions[0].complexity != 3 || functions[0].coverage != 1 || functions[0].score != 3 {
		t.Fatalf("covered function = %+v", functions[0])
	}
	if functions[1].complexity != 1 || functions[1].coverage != 0 || functions[1].score != 2 {
		t.Fatalf("uncovered function = %+v", functions[1])
	}
}

func TestReadCoverageRejectsMalformedInput(t *testing.T) {
	path := filepath.Join(t.TempDir(), "coverage.out")
	if err := os.WriteFile(path, []byte("mode: set\nnot-a-profile-line\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readCoverage(path); err == nil {
		t.Fatal("malformed coverage was accepted")
	}
}
