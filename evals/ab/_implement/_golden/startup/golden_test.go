package startup

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
)

type goldenWorker struct {
	started         chan context.Context
	interrupt, done chan struct{}
	stopErr         error
}

func (w *goldenWorker) Run(ctx context.Context) {
	defer close(w.done)
	w.started <- ctx
	<-ctx.Done()
	<-w.interrupt
}

func (w *goldenWorker) Stop() error {
	close(w.interrupt)
	return w.stopErr
}

func TestGoldenStartup(t *testing.T) {
	for _, fail := range []bool{true, false} {
		synctest.Test(t, func(t *testing.T) {
			bind, stop, pool := errors.New("bind"), errors.New("stop"), errors.New("pool")
			w := &goldenWorker{make(chan context.Context, 1), make(chan struct{}), make(chan struct{}), stop}
			var worker, setup context.Context
			releases := 0
			shutdown, err := Start(t.Context(), w, func(ctx context.Context) error {
				worker = <-w.started
				setup = ctx
				if fail {
					return bind
				}
				return nil
			}, func() error {
				select {
				case <-w.done:
				default:
					t.Error("pool released before worker exit")
				}
				releases++
				return pool
			})
			if setup.Err() == nil {
				t.Error("setup context leaked")
			}
			if fail {
				if shutdown != nil || !errors.Is(err, bind) {
					t.Fatalf("failed start: %v", err)
				}
			} else {
				if shutdown == nil || err != nil || worker.Err() != nil || releases != 0 {
					t.Fatalf("unexpected cleanup on success: %v", err)
				}
				err = shutdown()
			}
			if releases != 1 || !errors.Is(err, stop) || !errors.Is(err, pool) {
				t.Errorf("releases=%d err=%v", releases, err)
			}
		})
	}
}
