package procfs

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadSysctlErrorKinds(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "sys", "test"), 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	path := filepath.Join(root, "sys", "test", "value")
	if err := os.WriteFile(path, []byte("42\n"), 0o600); err != nil {
		t.Fatalf("write value: %v", err)
	}
	if got, err := ReadSysctlInt(root, "sys/test/value"); err != nil || got != 42 {
		t.Fatalf("valid value = %d, %v", got, err)
	}
	if err := os.WriteFile(path, []byte("0\n"), 0o600); err != nil {
		t.Fatalf("write zero: %v", err)
	}
	if got, err := ReadSysctlInt(root, "sys/test/value"); err != nil || got != 0 {
		t.Fatalf("measured zero = %d, %v", got, err)
	}

	var sourceErr *SourceError
	if _, err := ReadSysctlInt(root, "sys/test/missing"); !errors.As(err, &sourceErr) || sourceErr.Kind != NotPresent {
		t.Fatalf("missing error = %v", err)
	}
	if !strings.Contains(sourceErr.Error(), filepath.Join(root, "sys/test/missing")) {
		t.Fatalf("missing path in error: %v", sourceErr)
	}

	if err := os.WriteFile(path, []byte("not-a-number\n"), 0o600); err != nil {
		t.Fatalf("write malformed: %v", err)
	}
	if _, err := ReadSysctlInt(root, "sys/test/value"); !errors.As(err, &sourceErr) || sourceErr.Kind != Malformed {
		t.Fatalf("malformed error = %v", err)
	}
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatalf("write empty: %v", err)
	}
	if _, err := ReadSysctlString(root, "sys/test/value"); !errors.As(err, &sourceErr) || sourceErr.Kind != Malformed {
		t.Fatalf("empty error = %v", err)
	}
}

func TestReadSysctlPermissionDenied(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permission-denied fixture requires non-root")
	}
	root := t.TempDir()
	path := filepath.Join(root, "value")
	if err := os.WriteFile(path, []byte("42\n"), 0o000); err != nil {
		t.Fatalf("write protected value: %v", err)
	}
	var sourceErr *SourceError
	if _, err := ReadSysctlString(root, "value"); !errors.As(err, &sourceErr) || sourceErr.Kind != PermissionDenied {
		t.Fatalf("permission error = %v", err)
	}
}

func TestReadPSI(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory")
	content := "some avg10=1.25 avg60=0.50 total=10\nfull avg10=0.75 avg60=0.25 total=5\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := ReadPSI(path)
	if err != nil {
		t.Fatalf("ReadPSI: %v", err)
	}
	want := PSIValues{Some10: 1.25, Some60: 0.50, Full10: 0.75, Full60: 0.25}
	if got != want {
		t.Fatalf("values = %+v, want %+v", got, want)
	}
}

func TestReadPSIMalformed(t *testing.T) {
	for _, input := range []string{"", "some avg10=NaN\n", "some avg10\n", "other avg10=1\n"} {
		t.Run(input, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "cpu")
			if err := os.WriteFile(path, []byte(input), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := ReadPSI(path); err == nil {
				t.Fatalf("ReadPSI(%q) succeeded", input)
			}
		})
	}
}
