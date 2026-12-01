package executor

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

// AllowedBinaryPaths returns an independent list of directories for external tools.
func AllowedBinaryPaths() []string {
	return []string{
		"/usr/share/bcc/tools",
		"/usr/sbin",
		"/usr/bin",
		"/usr/local/bin",
		"/usr/local/sbin",
		"/usr/share/bcc/tools/old",
	}
}

// SecurityChecker verifies binary integrity and sanitizes execution environment.
type SecurityChecker struct {
	allowedPaths []string
}

// NewSecurityChecker creates a SecurityChecker with default allowed paths.
func NewSecurityChecker() *SecurityChecker {
	return &SecurityChecker{
		allowedPaths: AllowedBinaryPaths(),
	}
}

// ResolveBinary finds the named binary in allowed paths.
func (sc *SecurityChecker) ResolveBinary(tool string) (string, error) {
	return sc.ResolveAnyBinary(tool)
}

// ResolveAnyBinary tries candidate names in order within each allowed directory.
// Symlink targets must also remain in an allowed directory.
func (sc *SecurityChecker) ResolveAnyBinary(names ...string) (string, error) {
	for _, dir := range sc.allowedPaths {
		for _, name := range names {
			path := filepath.Join(dir, name)
			if _, err := os.Stat(path); err != nil {
				continue
			}
			resolved, err := filepath.EvalSymlinks(path)
			if err != nil {
				continue
			}
			for _, allowed := range sc.allowedPaths {
				if filepath.Dir(resolved) == allowed {
					return resolved, nil
				}
			}
		}
	}
	tool := ""
	if len(names) > 0 {
		tool = names[0]
	}
	return "", fmt.Errorf("tool %q not found in allowed paths: %v", tool, sc.allowedPaths)
}

// VerifyBinary checks that a binary meets security requirements:
//   - Must be in an allowed directory
//   - Must be owned by root
//   - Must not be world-writable
func (sc *SecurityChecker) VerifyBinary(path string) error {
	// Check the binary is in an allowed directory
	absPath, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("resolve path: %w", err)
	}

	dir := filepath.Dir(absPath)
	allowed := slices.Contains(sc.allowedPaths, dir)
	if !allowed {
		return fmt.Errorf("binary %q is not in an allowed directory", absPath)
	}

	// Check file info
	info, err := os.Stat(absPath)
	if err != nil {
		return fmt.Errorf("stat %q: %w", absPath, err)
	}

	// Check not a directory
	if info.IsDir() {
		return fmt.Errorf("%q is a directory", absPath)
	}

	perm := info.Mode().Perm()
	if perm&0020 != 0 {
		return fmt.Errorf("binary %q is group-writable (mode=%s)", absPath, info.Mode())
	}
	if perm&0002 != 0 {
		return fmt.Errorf("binary %q is world-writable (mode=%s)", absPath, info.Mode())
	}
	if err := verifyParentDirectories(dir); err != nil {
		return fmt.Errorf("binary %q: %w", absPath, err)
	}

	// Check ownership (root) and permissions on Linux
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		if stat.Uid != 0 {
			return fmt.Errorf("binary %q is not owned by root (uid=%d)", absPath, stat.Uid)
		}
	}

	return nil
}

func verifyParentDirectories(dir string) error {
	for current := dir; ; current = filepath.Dir(current) {
		info, err := os.Stat(current)
		if err != nil {
			return fmt.Errorf("stat parent directory %q: %w", current, err)
		}
		perm := info.Mode().Perm()
		if perm&0022 != 0 && info.Mode()&os.ModeSticky == 0 {
			return fmt.Errorf("parent directory %q is group- or world-writable (mode=%s)", current, info.Mode())
		}
		parent := filepath.Dir(current)
		if parent == current {
			return nil
		}
	}
}

// SanitizeEnv creates a minimal, safe subprocess environment.
// Only essential variables are kept — prevents environment injection attacks.
func (sc *SecurityChecker) SanitizeEnv() []string {
	safeVars := map[string]bool{
		"LANG":   true,
		"LC_ALL": true,
		"TERM":   true,
		"TMPDIR": true,
	}

	var env []string
	for _, e := range os.Environ() {
		parts := strings.SplitN(e, "=", 2)
		if len(parts) == 2 && safeVars[parts[0]] {
			env = append(env, e)
		}
	}

	return append(env,
		"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
		"HOME=",
		"PYTHONNOUSERSITE=1",
	)
}
