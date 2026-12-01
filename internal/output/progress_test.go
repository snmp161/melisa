package output

import (
	"bytes"
	"strings"
	"testing"

	"github.com/snmp161/melisa/internal/logging"
)

func TestProgressLogEnabled(t *testing.T) {
	var output bytes.Buffer
	progress := NewProgressWithLogger(logging.New(&output, false, false), true)
	progress.Log("hello %s", "world")
	if !strings.Contains(output.String(), "hello world") {
		t.Errorf("expected 'hello world' in output, got %q", output.String())
	}
}

func TestProgressLogDisabled(t *testing.T) {
	var output bytes.Buffer
	progress := NewProgressWithLogger(logging.New(&output, true, false), false)
	progress.Log("should not appear")
	if output.Len() != 0 {
		t.Errorf("quiet mode should produce no output, got %q", output.String())
	}
}

func TestProgressLoggerIsCapturable(t *testing.T) {
	var output bytes.Buffer
	progress := NewProgressWithLogger(logging.New(&output, false, true), true)
	progress.Log("message %d", 1)
	if !strings.Contains(output.String(), "message 1") {
		t.Fatalf("output = %q", output.String())
	}
}
