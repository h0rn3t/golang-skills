# Advanced Concurrency Patterns

> Sources: https://pkg.go.dev/golang.org/x/sync/errgroup; source/effective-go/effective_go.html (Concurrency)
> Authority: advisory
> Last verified: 2026-09-29

Situational patterns for bounded work, request/response multiplexing, and
CPU-bound parallelization.

## Contents

- [Bounded Work with errgroup](#bounded-work-with-errgroup)
- [Channels of Channels](#channels-of-channels)
- [CPU-Bound Parallelization](#cpu-bound-parallelization)

## Bounded Work with errgroup

If a failure must cancel related work, check `go.mod`.

- If it requires `golang.org/x/sync`, use `errgroup`. For finite input, limit
  active tasks with `SetLimit`.
- Otherwise, use `wg.Go`, a buffered-channel semaphore and
  `context.WithCancelCause`. The parent may cancel first. Save the first
  worker error separately with `sync.Once`. Wait for all workers before
  you return that error ([error ownership](../../go-error-handling/SKILL.md)).
  For new dependencies, follow [go-packages](../../go-packages/SKILL.md).

Keep a worker pool when the contract requires queue ownership or long-lived workers.

```go
func processAll(ctx context.Context, items []Item, limit int) error {
    g, groupCtx := errgroup.WithContext(ctx)
    g.SetLimit(max(limit, 1)) // 0 blocks every Go forever; a negative limit is unbounded
    for _, item := range items {
        g.Go(func() error { return process(groupCtx, item) })
    }
    return g.Wait()
}
```

Make `process` check cancellation, including during blocking I/O and channel
operations. The loop submits all remaining items after a failure. Each task
must return promptly when it sees the cancelled context.

- Set the limit before starting tasks. Never change it while tasks run.
  `SetLimit(0)` blocks every `Go` call forever, and an unset config field
  gives 0. A negative limit means no bound.
- When the group is full, `Go` blocks even if the context cancels.
  Avoid nested submissions to the same saturated group.
  For cancellable admission, use a context-aware semaphore or worker queue.
- `Wait` waits for **all started tasks**. It returns the first non-nil error.
- `WithContext` cancels the derived context on the first task error or when
  `Wait` returns, even on success. Use the parent context after `Wait`.

For independent failures that must all be collected, see
[go-error-handling](../../go-error-handling/SKILL.md#error-flow).
Source: [errgroup API](https://pkg.go.dev/golang.org/x/sync/errgroup).

---

## Channels of Channels

Give each client a separate reply channel. Put the channel in the request struct.

```go
type Request struct {
    args       []int
    f          func([]int) int
    resultChan chan int
}
```

The client sends a request with a function, its arguments, and a channel on
which to receive the result:

```go
request := &Request{[]int{3, 4, 5}, sum, make(chan int, 1)} // one slot: the reply never blocks the server
clientRequests <- request
fmt.Printf("answer: %d\n", <-request.resultChan)
```

Give the reply channel one slot. The server can then send a reply even if
the client stops waiting. An unbuffered send would block the handler forever.

---

## CPU-Bound Parallelization

When a computation can be broken into independent pieces, parallelize it across
CPU cores using a `sync.WaitGroup` to wait for completion. Use `WaitGroup.Go`
so the add/done bookkeeping stays coupled to the goroutine:

```go
type Vector []float64

func (v Vector) DoSome(i, n int, u Vector) {
    for ; i < n; i++ {
        v[i] += u.Op(v[i])
    }
}

func (v Vector) DoAll(u Vector) {
    numCPU := runtime.GOMAXPROCS(0)
    var wg sync.WaitGroup
    for i := range numCPU {
        wg.Go(func() {
            v.DoSome(i*len(v)/numCPU, (i+1)*len(v)/numCPU, u)
        })
    }
    wg.Wait()
}
```

Use `runtime.GOMAXPROCS(0)` to size the worker group. `runtime.NumCPU()`
uses the process affinity mask and ignores the cgroup CPU limit.
It can start 64 workers on a 64-core host even with a two-CPU quota.
See [go-performance](../../go-performance/SKILL.md#runtime-settings).
