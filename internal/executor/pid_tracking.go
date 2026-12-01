package executor

import (
	"context"

	"github.com/snmp161/melisa/internal/observer"
)

type pidTrackerContextKey struct{}

// WithPIDTracker attaches the collection's PID tracker to tool execution.
func WithPIDTracker(ctx context.Context, tracker *observer.PIDTracker) context.Context {
	if tracker == nil {
		return ctx
	}
	return context.WithValue(ctx, pidTrackerContextKey{}, tracker)
}

func pidTrackerFromContext(ctx context.Context) *observer.PIDTracker {
	tracker, _ := ctx.Value(pidTrackerContextKey{}).(*observer.PIDTracker)
	return tracker
}
