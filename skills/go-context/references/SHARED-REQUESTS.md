# Shared Requests

> Sources: https://pkg.go.dev/context; Go 1.27 standard library
> Authority: project policy; `context` semantics follow the package documentation
> Last verified: 2026-12-25

`Get` starts one load per key. Each caller can leave alone. The load stops
when the last caller leaves or when `limit` passes. `load` must return when
its context ends, as HTTP and SQL clients do.

Precondition: `load` must not panic. This example does not recover, so a panic
in `load` ends the process. If the contract promises an error instead, replace
`s.load(ctx, key)` with
[`guarded(ctx, s.load, key)`](../../go-defensive/references/PANIC-RECOVER.md#recover-around-a-shared-call).

```go
type call struct {
	done    chan struct{} // closed once val and err are set
	val     string
	err     error
	waiters int // guarded by Shared.mu
	cancel  context.CancelFunc
}

type Shared struct {
	load  func(ctx context.Context, key string) (string, error)
	limit time.Duration // bounds a source that hangs
	mu    sync.Mutex    // guards calls; never held across load
	calls map[string]*call
}

func (s *Shared) Get(ctx context.Context, key string) (string, error) {
	s.mu.Lock()
	c, ok := s.calls[key]
	if !ok {
		loadCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.limit)
		c = &call{done: make(chan struct{}), cancel: cancel}
		s.calls[key] = c
		go s.run(loadCtx, key, c)
	}
	c.waiters++
	s.mu.Unlock()

	select {
	case <-c.done:
		return c.val, c.err
	case <-ctx.Done():
		s.leave(key, c)
		return "", context.Cause(ctx)
	}
}

func (s *Shared) run(ctx context.Context, key string, c *call) {
	defer c.cancel()
	c.val, c.err = s.load(ctx, key)
	s.forget(key, c)
	close(c.done)
}

func (s *Shared) leave(key string, c *call) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c.waiters--; c.waiters == 0 {
		c.cancel()
		if s.calls[key] == c {
			delete(s.calls, key) // the next caller starts a new load
		}
	}
}

func (s *Shared) forget(key string, c *call) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.calls[key] == c {
		delete(s.calls, key)
	}
}
```
