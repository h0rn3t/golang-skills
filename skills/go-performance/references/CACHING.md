# Read before adding or changing a cache

> Sources: project workflow, Go 1.27 standard library and linked owner guidance.
> Authority: project policy for examples and workflow.
> Last verified: 2026-12-12

## Caching

> **Normative**: Cache what a profile shows is expensive and read far more
> often than it changes. A cached fast call buys nothing and adds a staleness
> bug.

- **The key is every input the answer depends on**: the tenant, caller,
  locale, or permissions it was computed for, including those that arrive in
  `ctx`. A key of the user ID alone serves one tenant's record to another.
  A loader that dedups within one request (a GraphQL DataLoader) is built per
  request; shared by the process, it is a cache with no tenant in its key.
- **One expiry rule, stated.** The TTL is the staleness the caller accepts. A
  balance, a permission, or stock at checkout is not cached. A failed load is
  returned and not kept. A write deletes the key after its transaction
  commits and never stores the value it was handed: two writers that commit
  in one order and set the cache in the other keep the older value until the
  TTL. Only a load fills.
- **Concurrent misses share one load**, or a cold hot key sends every waiting
  request to the origin at once. Use `golang.org/x/sync/singleflight` where the
  module already requires `golang.org/x/sync`, otherwise the in-flight entry
  below. The lock guards the map and is never held across the load, so one
  slow key does not stall the rest. The load takes the first caller's `ctx`
  values but not its cancellation (`context.WithoutCancel`), so a caller that
  leaves fails no other waiter, and `load` sets its own deadline; the entry is
  finished in a `defer`, so a panicking `load` does not leave its key loading
  for good.
- **Bounded**: a cap on the entry count, or a sweep of expired entries; a key
  space the code does not bound (user IDs, query strings) needs one, since
  replacing an expired entry on its next read never frees a key that is not
  read again. Measure retained capacity after sweeping a burst before replacing the map: [go-data-structures](../../go-data-structures/SKILL.md#map-capacity-after-a-burst).
  Interning repeated values is `unique.Make`; a map of `weak.Pointer`
  is not a cache, since its entries die at the next
  GC and its keys stay unless `runtime.AddCleanup` deletes them.

```go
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
	e.rate, e.err = r.load(context.WithoutCancel(ctx), key) // its values, not its cancel
	return e.rate, e.err
}
```

---
