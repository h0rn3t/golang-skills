// Package joblog records worker events.
package joblog

import (
	"context"
	"log/slog"
)

type loggerKey struct{}

// WithLogger attaches the worker's logger, including its job fields.
func WithLogger(ctx context.Context, logger *slog.Logger) context.Context {
	return context.WithValue(ctx, loggerKey{}, logger)
}

func loggerFromCtx(ctx context.Context) *slog.Logger {
	if logger, ok := ctx.Value(loggerKey{}).(*slog.Logger); ok && logger != nil {
		return logger
	}
	return slog.Default()
}

// Completed records one info event "completed" with an integer field
// "rows" and the job fields. Workers without a logger use the default.
func Completed(ctx context.Context, rows int) {
	panic("not implemented")
}
