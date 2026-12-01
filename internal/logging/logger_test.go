package logging

import (
	"bytes"
	"strings"
	"testing"
)

func TestLoggerQuietAndVerboseLevels(t *testing.T) {
	var quiet bytes.Buffer
	logger := New(&quiet, true, false)
	logger.Infof("info")
	logger.Debugf("debug")
	logger.Errorf("error")
	if got := quiet.String(); !strings.Contains(got, "level=ERROR msg=error") || strings.Contains(got, "msg=info") || strings.Contains(got, "msg=debug") {
		t.Fatalf("quiet output = %q", got)
	}

	var verbose bytes.Buffer
	logger = New(&verbose, true, true)
	logger.Infof("info")
	logger.Debugf("debug")
	for _, want := range []string{"level=INFO msg=info", "level=DEBUG msg=debug"} {
		if !strings.Contains(verbose.String(), want) {
			t.Errorf("verbose output %q does not contain %q", verbose.String(), want)
		}
	}
}

func TestNilWriterDiscardsOutput(_ *testing.T) {
	logger := New(nil, false, false)
	logger.Infof("info")
	logger.Debugf("debug")
	logger.Errorf("error")
}
