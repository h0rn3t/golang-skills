// Package ctxprop holds context propagation: a dropped parent, a passed
// parent, and a deliberately detached one.
package ctxprop

import (
	"context"
	"time"
)

func fetch(ctx context.Context, id string) (string, error) {
	select {
	case <-ctx.Done():
		return "", context.Cause(ctx)
	case <-time.After(time.Millisecond):
		return id, nil
	}
}

func lookupDetached(id string) (string, error) {
	return fetch(context.Background(), id)
}

// Dropped calls a helper that starts from context.Background.
func Dropped(ctx context.Context, id string) (string, error) {
	_ = ctx
	return lookupDetached(id)
}

// Passed hands the caller's context down.
func Passed(ctx context.Context, id string) (string, error) {
	return fetch(ctx, id)
}

// Detached outlives the request on purpose and keeps its values.
func Detached(ctx context.Context, id string) (string, error) {
	return fetch(context.WithoutCancel(ctx), id)
}
