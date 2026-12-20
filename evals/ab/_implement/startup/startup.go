// Package startup supervises a worker during a service readiness probe.
package startup

import "context"

// Worker owns a blocking read. Stop releases the read even if the context
// has already been cancelled. Only Run may use the shared pool.
type Worker interface {
	Run(context.Context)
	Stop() error
}

// Start starts w.Run with a child of app, then probes with a separate
// temporary child of app. Cancel the probe context as soon as probe returns.
// On failure cancel the worker, call Stop once to interrupt blocking I/O,
// wait for Run to exit, then release the pool once. Return all errors and
// no shutdown function. On success keep the worker alive and return a
// shutdown function that performs the same cleanup when called once.
func Start(app context.Context, w Worker, probe func(context.Context) error, release func() error) (func() error, error) {
	panic("not implemented")
}
