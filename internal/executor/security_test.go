package executor

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func secureFixtureDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	// #nosec G302 -- fixture directories need execute permission.
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatalf("chmod secure fixture dir: %v", err)
	}
	return dir
}

func TestSecuritySanitizeEnv(t *testing.T) {
	env := NewSecurityChecker().SanitizeEnv()
	values := make(map[string]string, len(env))
	for _, entry := range env {
		key, value, ok := strings.Cut(entry, "=")
		if !ok {
			t.Fatalf("invalid environment entry: %q", entry)
		}
		values[key] = value
		for _, prefix := range []string{"AWS_", "GITHUB_", "SSH_", "GPG_", "SECRET"} {
			if strings.HasPrefix(key, prefix) {
				t.Errorf("leaked sensitive env var: %s", key)
			}
		}
	}
	if values["PATH"] != "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin" {
		t.Errorf("PATH = %q", values["PATH"])
	}
	if value, ok := values["HOME"]; !ok || value != "" {
		t.Errorf("HOME = %q, present=%v; want empty", value, ok)
	}
	if values["PYTHONNOUSERSITE"] != "1" {
		t.Errorf("PYTHONNOUSERSITE = %q, want 1", values["PYTHONNOUSERSITE"])
	}
}

func TestSecurityVerifyBinaryBadPath(t *testing.T) {
	if err := NewSecurityChecker().VerifyBinary("/tmp/malicious-tool"); err == nil {
		t.Error("expected error for non-allowed path")
	}
}

func TestSecurityRejectsSnapBin(t *testing.T) {
	if err := NewSecurityChecker().VerifyBinary("/snap/bin/opensnoop"); err == nil {
		t.Fatal("snap binary path was accepted")
	}
	for _, path := range AllowedBinaryPaths() {
		if path == "/snap/bin" {
			t.Fatal("/snap/bin remains in allowed paths")
		}
	}
}

func TestSecurityResolveNonexistent(t *testing.T) {
	if _, err := NewSecurityChecker().ResolveBinary("nonexistent-tool-xyz"); err == nil {
		t.Error("expected error for nonexistent tool")
	}
}

func TestAllowedPaths(t *testing.T) {
	expectedPaths := []string{
		"/usr/share/bcc/tools",
		"/usr/sbin",
		"/usr/bin",
		"/usr/local/bin",
	}
	for _, expected := range expectedPaths {
		if !slices.Contains(AllowedBinaryPaths(), expected) {
			t.Errorf("expected allowed path: %s", expected)
		}
	}
}

func TestVerifyBinaryRejectsWritableModes(t *testing.T) {
	for _, tt := range []struct {
		name string
		mode os.FileMode
		want string
	}{
		{name: "group writable", mode: 0o720, want: "group-writable"},
		{name: "world writable", mode: 0o702, want: "world-writable"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := secureFixtureDir(t)
			path := filepath.Join(dir, "tool")
			if err := os.WriteFile(path, []byte("fixture"), 0o600); err != nil {
				t.Fatalf("write fixture: %v", err)
			}
			if err := os.Chmod(path, tt.mode); err != nil {
				t.Fatalf("chmod fixture: %v", err)
			}
			checker := &SecurityChecker{allowedPaths: []string{dir}}
			if err := checker.VerifyBinary(path); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("VerifyBinary error = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestVerifyBinaryRejectsWritableParent(t *testing.T) {
	root := t.TempDir()
	binDir := filepath.Join(root, "bin")
	if err := os.MkdirAll(binDir, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	path := filepath.Join(binDir, "tool")
	if err := os.WriteFile(path, []byte("fixture"), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	// #nosec G302 -- the test intentionally creates a writable parent.
	if err := os.Chmod(root, 0o777); err != nil {
		t.Fatalf("chmod parent: %v", err)
	}
	checker := &SecurityChecker{allowedPaths: []string{binDir}}
	if err := checker.VerifyBinary(path); err == nil || !strings.Contains(err.Error(), "parent directory") {
		t.Fatalf("VerifyBinary error = %v, want writable parent", err)
	}
}

func TestVerifyBinaryOwnershipCheck(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("non-root ownership fixture requires a non-root test process")
	}
	dir := secureFixtureDir(t)
	path := filepath.Join(dir, "tool")
	if err := os.WriteFile(path, []byte("fixture"), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	checker := &SecurityChecker{allowedPaths: []string{dir}}
	if err := checker.VerifyBinary(path); err == nil || !strings.Contains(err.Error(), "not owned by root") {
		t.Fatalf("VerifyBinary error = %v, want root ownership failure", err)
	}
}

func TestVerifyBinaryRejectsDirectory(t *testing.T) {
	dir := secureFixtureDir(t)
	checker := &SecurityChecker{allowedPaths: []string{filepath.Dir(dir)}}
	if err := checker.VerifyBinary(dir); err == nil || !strings.Contains(err.Error(), "is a directory") {
		t.Fatalf("VerifyBinary error = %v", err)
	}
}

func TestVerifyBinaryAcceptsSystemBinary(t *testing.T) {
	const path = "/usr/bin/sleep"
	if _, err := os.Stat(path); err != nil {
		t.Skip("system sleep binary is unavailable")
	}
	if err := NewSecurityChecker().VerifyBinary(path); err != nil {
		t.Fatalf("system binary was rejected: %v", err)
	}
}
