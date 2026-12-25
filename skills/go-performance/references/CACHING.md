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
   - Finish the entry once, in a `defer`, so a panic cannot block the key
     forever. Store the result, remove a failed entry, then wake the waiters.
   - Choose what a panic in `load` does. In the example it continues in the
     caller that started the load, and the waiters get an error. If the contract
     promises every caller an error, or the load runs in its own goroutine,
     [recover around the load alone](../../go-defensive/references/PANIC-RECOVER.md#recover-around-a-shared-call).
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
	if ok && (e.at.IsZero() || time.Since(e.at) < r.ttl) {
		r.mu.Unlock()
		select {
		case <-e.done:
			return e.rate, e.err
		case <-ctx.Done():
			return 0, ctx.Err()
		}
	}
	e = &entry{done: make(chan struct{}), err: errors.New("rates: load panicked")}
	r.entries[key] = e
	r.mu.Unlock()
	defer func() { // also after a panic in load: waiters wake, the key is retried
		r.mu.Lock()
		e.at = time.Now()
		if e.err != nil && r.entries[key] == e {
			delete(r.entries, key) // a failed load is not kept; a newer entry for key is not ours
		}
		r.mu.Unlock()
		close(e.done)
	}()
	loadCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), loadTimeout) // ctx's values, not its cancel
	defer cancel()
	e.rate, e.err = r.load(loadCtx, key)
	return e.rate, e.err
}
```

---
