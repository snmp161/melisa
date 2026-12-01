// Package logging provides the shared structured logger for Melisa.
package logging

import (
	"context"
	"fmt"
	"io"
	"log/slog"
)

// Logger writes leveled messages through one slog handler.
type Logger struct {
	logger *slog.Logger
}

// New creates a logger. Quiet suppresses info/debug; verbose enables debug.
func New(writer io.Writer, quiet, verbose bool) *Logger {
	if writer == nil {
		writer = io.Discard
	}
	level := slog.LevelInfo
	if quiet {
		level = slog.LevelError
	}
	if verbose {
		level = slog.LevelDebug
	}
	return &Logger{
		logger: slog.New(slog.NewTextHandler(writer, &slog.HandlerOptions{Level: level})),
	}
}

func (l *Logger) log(level slog.Level, format string, args ...any) {
	if l == nil || l.logger == nil {
		return
	}
	l.logger.Log(context.Background(), level, fmt.Sprintf(format, args...))
}

// Infof logs ordinary progress information.
func (l *Logger) Infof(format string, args ...any) {
	l.log(slog.LevelInfo, format, args...)
}

// Debugf logs diagnostic details.
func (l *Logger) Debugf(format string, args ...any) {
	l.log(slog.LevelDebug, format, args...)
}

// Errorf logs failures, including in quiet mode.
func (l *Logger) Errorf(format string, args ...any) {
	l.log(slog.LevelError, format, args...)
}
