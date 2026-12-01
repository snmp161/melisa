// Package output handles report serialization and progress reporting.
package output

import (
	"fmt"
	"time"

	"github.com/snmp161/melisa/internal/logging"
)

// Progress reports collection status through the configured logger.
type Progress struct {
	enabled bool
	start   time.Time
	logger  *logging.Logger
}

// NewProgressWithLogger creates a Progress reporter with an injected logger.
func NewProgressWithLogger(logger *logging.Logger, enabled bool) *Progress {
	return &Progress{enabled: enabled, start: time.Now(), logger: logger}
}

// Log prints a progress message if enabled.
func (p *Progress) Log(format string, args ...any) {
	if !p.enabled {
		return
	}
	elapsed := time.Since(p.start).Round(time.Millisecond)
	p.logger.Infof("[%s] %s", elapsed, fmt.Sprintf(format, args...))
}
