# Read before adding or changing a cache

> Sources: project workflow, Go 1.27 standard library and linked owner guidance.
> Authority: project policy for examples and workflow.
> Last verified: 2026-12-12

## Caching

> **Normative**: Cache only expensive operations that a profile identifies.
> Check that reads occur far more often than changes.

1. **Build the key.** Include every input that can change the result.
   Check tenant, caller, locale and permissions, including values from `ctx`.
   A user ID alone can expose another tenant's record.
   Create a request-scoped loader such as GraphQL DataLoader per request.
   Sharing it across requests can omit tenant identity.
2. **State the expiry rule.** Match the TTL to acceptable staleness.
   Never cache balances, permissions or stock at checkout.
   Return failed loads without caching them.
3. **Invalidate after commit.** Delete the key once the transaction commits.
   Never populate the cache from the write. Writers can update the cache
   in reverse commit order and retain stale data until expiry. Only loads fill it.
   A load that began before the commit can still finish after the delete. The
   entry below is safe because the late load no longer owns the key. With
   `singleflight`, call `Forget` too and count invalidations per key. Store a
   result only if the count did not change during the load.
4. **Share one load for concurrent misses on the same key.**
   - If the module already requires `golang.org/x/sync`, use
     `golang.org/x/sync/singleflight`. Otherwise use the in-flight entry below.
   - Lock the map. Release the lock before loading so other keys can proceed.
   - Keep the first caller's values but drop its cancellation with
     `context.WithoutCancel`, so a caller that leaves cannot fail other
     waiters. Give `load` its own deadline.
     A cache can finish the load after the last caller leaves, because the
     result serves later callers. Without a cache, follow
     [shared requests](../../go-context/SKILL.md#shared-requests).
   - Run the load in its own goroutine, so the caller that started it can leave
     like any other.
   - Finish the entry once. Store the result, remove a failed entry, then wake the waiters.
   - A panic in that goroutine would end the process, so
     [recover around the load alone](../../go-defensive/references/PANIC-RECOVER.md#recover-around-a-shared-call).
     Then every caller gets an error and the next call loads again.
5. **Bound the cache.** For unbounded keys such as user IDs and query strings,
   cap the entry count or sweep expired entries. Expiry on read alone retains
   keys that nobody reads again. After a burst, sweep first.
   [Measure retained capacity](../../go-data-structures/SKILL.md#map-capacity-after-a-burst)
   before replacing the map.

Use `unique.Make` to intern repeated values. Avoid a cache of `weak.Pointer`
values. GC can reclaim the values while keys remain unless
`runtime.AddCleanup` removes them.

```go
const loadTimeout = 5 * time.Second // without it a hung load blocks its key forever

type rateKey struct{ tenant, pair string } // every input the rate depends on

type entry struct {
	done chan struct{} // closed once rate and err are set
	rate float64
	err  error
	at   time.Time // zero while loading
}

type Rates struct {
	load    func(ctx context.Context, key rateKey) (float64, error)
	ttl     time.Duration
	mu      sync.Mutex         // guards entries; never held across load
	entries map[rateKey]*entry // bounded: tenants times currency pairs
}

func (r *Rates) Get(ctx context.Context, key rateKey) (float64, error) {
	r.mu.Lock()
	e, ok := r.entries[key]
	if !ok || !e.at.IsZero() && time.Since(e.at) >= r.ttl {
		e = &entry{done: make(chan struct{})}
		r.entries[key] = e
		go r.fill(context.WithoutCancel(ctx), key, e) // ctx's values, not its cancel
	}
	r.mu.Unlock()
	select { // the caller that started the load can leave too
	case <-e.done:
		return e.rate, e.err
	case <-ctx.Done():
		return 0, ctx.Err()
	}
}

func (r *Rates) fill(ctx context.Context, key rateKey, e *entry) {
	ctx, cancel := context.WithTimeout(ctx, loadTimeout)
	defer cancel()
	e.rate, e.err = r.guardedLoad(ctx, key)
	r.mu.Lock()
	e.at = time.Now()
	if e.err != nil && r.entries[key] == e {
		delete(r.entries, key) // a failed load is not kept; a newer entry for key is not ours
	}
	r.mu.Unlock()
	close(e.done)
}

// guardedLoad turns a panic of load into an error: fill's goroutine has no caller to recover it.
func (r *Rates) guardedLoad(ctx context.Context, key rateKey) (rate float64, err error) {
	defer func() {
		if p := recover(); p != nil {
			slog.ErrorContext(ctx, "rates: load panic", "panic", p, "stack", string(debug.Stack()))
			err = errors.New("rates: load failed")
		}
	}()
	return r.load(ctx, key)
}
```

---
