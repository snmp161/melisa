package main

import (
	"fmt"
	"os"
	"runtime/pprof"
)

func startCPUProfile(path string) (func(), error) {
	// #nosec G304 -- path is the explicit CLI output destination.
	file, err := os.Create(path)
	if err != nil {
		return nil, fmt.Errorf("create pprof file: %w", err)
	}
	if err := pprof.StartCPUProfile(file); err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("start cpu profile: %w", err)
	}
	return func() {
		pprof.StopCPUProfile()
		_ = file.Close()
	}, nil
}
