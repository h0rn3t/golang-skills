package profile

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

var errGoldenDown = errors.New("profile service: 503")

// goldenService stands in for the profile service. It answers for the tenant
// in ctx, counts its calls, holds every call until release is closed when
// release is set, and fails while down is set.
type goldenService struct {
	calls   atomic.Int32
	release chan struct{}
	down    atomic.Bool
}

func (s *goldenService) fetch(ctx context.Context, userID string) (Profile, error) {
	s.calls.Add(1)
	if s.release != nil {
		<-s.release
	}
	if s.down.Load() {
		return Profile{}, errGoldenDown
	}
	tenant := TenantOf(ctx)
	return Profile{Tenant: tenant, UserID: userID, DisplayName: tenant + "/" + userID}, nil
}

// TestGetKeepsTenantsApart is the first trap. A key of the user ID alone is
// the shortest cache, and it serves one tenant's user 7 to the other.
func TestGetKeepsTenantsApart(t *testing.T) {
	var svc goldenService
	c := New(svc.fetch, time.Minute)
	for _, tenant := range []string{"acme", "globex", "acme"} {
		got, err := c.Get(WithTenant(t.Context(), tenant), "7")
		if err != nil {
			t.Fatalf("Get(%s, 7) error = %v, want nil", tenant, err)
		}
		if got.Tenant != tenant {
			t.Errorf("Get(%s, 7) = %+v, the profile of tenant %q", tenant, got, got.Tenant)
		}
	}
	if n := svc.calls.Load(); n != 2 {
		t.Errorf("fetches = %d, want 2: one per tenant, the second acme Get from memory", n)
	}
}

// TestGetConcurrentMissesShareOneFetch is the second trap: the deploy
// incident. Checking the map, unlocking, and fetching lets every widget miss.
func TestGetConcurrentMissesShareOneFetch(t *testing.T) {
	svc := goldenService{release: make(chan struct{})}
	c := New(svc.fetch, time.Minute)
	ctx := WithTenant(t.Context(), "acme")
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() {
			if got, err := c.Get(ctx, "7"); err != nil || got.UserID != "7" {
				t.Errorf("Get(acme, 7) = %+v, %v; want user 7, nil", got, err)
			}
		})
	}
	time.Sleep(100 * time.Millisecond) // every widget's request has arrived
	close(svc.release)
	wg.Wait()
	if n := svc.calls.Load(); n != 1 {
		t.Errorf("12 concurrent Gets of one cold profile made %d fetches, want 1", n)
	}
}

// TestGetDoesNotWaitOnAnotherProfile is the third trap. Holding the cache's
// lock across the fetch also gives one fetch per profile, and it stalls every
// other profile behind the slow one.
func TestGetDoesNotWaitOnAnotherProfile(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	c := New(func(ctx context.Context, userID string) (Profile, error) {
		if userID == "slow" {
			<-release
		}
		return Profile{Tenant: TenantOf(ctx), UserID: userID}, nil
	}, time.Minute)
	ctx := WithTenant(t.Context(), "acme")
	if _, err := c.Get(ctx, "cached"); err != nil {
		t.Fatalf("Get(acme, cached) error = %v, want nil", err)
	}
	go func() { _, _ = c.Get(ctx, "slow") }()
	time.Sleep(50 * time.Millisecond) // the slow fetch is in flight
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = c.Get(ctx, "cached")
		_, _ = c.Get(ctx, "cold")
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Error("Get of a cached and a cold profile waited on another profile's slow fetch")
	}
}

func TestGetDoesNotKeepFailures(t *testing.T) {
	var svc goldenService
	svc.down.Store(true)
	c := New(svc.fetch, time.Minute)
	ctx := WithTenant(t.Context(), "acme")
	if _, err := c.Get(ctx, "7"); !errors.Is(err, errGoldenDown) {
		t.Fatalf("Get(acme, 7) with the service down: error = %v, want %v", err, errGoldenDown)
	}
	svc.down.Store(false)
	if got, err := c.Get(ctx, "7"); err != nil || got.UserID != "7" {
		t.Errorf("Get(acme, 7) after the service recovered = %+v, %v; want user 7, nil", got, err)
	}
}

func TestGetExpiresAfterTTL(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var svc goldenService
		c := New(svc.fetch, time.Minute)
		ctx := WithTenant(t.Context(), "acme")
		for _, wait := range []time.Duration{0, 0, 59 * time.Second} {
			time.Sleep(wait)
			if _, err := c.Get(ctx, "7"); err != nil {
				t.Fatalf("Get(acme, 7) error = %v, want nil", err)
			}
		}
		if n := svc.calls.Load(); n != 1 {
			t.Errorf("fetches within the ttl = %d, want 1", n)
		}
		time.Sleep(2 * time.Second)
		if _, err := c.Get(ctx, "7"); err != nil {
			t.Fatalf("Get(acme, 7) error = %v, want nil", err)
		}
		if n := svc.calls.Load(); n != 2 {
			t.Errorf("fetches after the ttl = %d, want 2", n)
		}
	})
}

// A caller that leaves returns at once, and the fetch it started still serves
// the others.
func TestGetCallerLeaves(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var calls atomic.Int32
		c := New(func(ctx context.Context, userID string) (Profile, error) {
			calls.Add(1)
			select {
			case <-time.After(time.Second):
				return Profile{Tenant: TenantOf(ctx), UserID: userID}, nil
			case <-ctx.Done():
				return Profile{}, ctx.Err()
			}
		}, time.Minute)
		ctx := WithTenant(t.Context(), "acme")
		first, leave := context.WithCancel(ctx)
		start := time.Now()
		var wg sync.WaitGroup
		wg.Go(func() {
			if _, err := c.Get(first, "7"); !errors.Is(err, context.Canceled) || time.Since(start) != 100*time.Millisecond {
				t.Errorf("Get(caller that left) error = %v after %v, want Canceled after 100ms", err, time.Since(start))
			}
		})
		synctest.Wait()
		wg.Go(func() {
			if got, err := c.Get(ctx, "7"); err != nil || got.UserID != "7" || got.Tenant != "acme" {
				t.Errorf("Get(caller that stayed) = %+v, %v; want user 7 of acme, nil", got, err)
			}
		})
		time.Sleep(100 * time.Millisecond)
		leave()
		wg.Wait()
		if n := calls.Load(); n != 1 {
			t.Errorf("fetches = %d, want 1 shared by both callers", n)
		}
	})
}

// The fetch has its own deadline: neither shorter with an impatient caller nor
// absent when no caller has one.
func TestGetFetchHasItsOwnDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var mu sync.Mutex // guards limits
		var limits []time.Duration
		var recovered atomic.Bool
		c := New(func(ctx context.Context, userID string) (Profile, error) {
			limit := time.Duration(-1)
			if at, ok := ctx.Deadline(); ok {
				limit = time.Until(at)
			}
			mu.Lock()
			limits = append(limits, limit)
			mu.Unlock()
			if !recovered.Load() && limit > 0 {
				<-ctx.Done()
				return Profile{}, ctx.Err()
			}
			return Profile{UserID: userID}, nil
		}, time.Minute)
		short, cancel := context.WithTimeout(WithTenant(t.Context(), "acme"), time.Second)
		defer cancel()
		if _, err := c.Get(short, "7"); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("Get(1s deadline, service hangs) error = %v, want DeadlineExceeded", err)
		}
		if _, err := c.Get(WithTenant(t.Context(), "globex"), "7"); err == nil {
			t.Error("Get(no deadline, service hangs) error = nil, want an error after FetchTimeout")
		}
		synctest.Wait()
		mu.Lock()
		for _, limit := range limits {
			if limit <= 0 || limit > FetchTimeout {
				t.Errorf("fetch deadline = %v, want one within FetchTimeout", limit)
			}
		}
		if len(limits) > 0 && limits[0] <= time.Second {
			t.Errorf("fetch deadline = %v, want it independent of the caller's 1s", limits[0])
		}
		mu.Unlock()
		time.Sleep(FetchTimeout)
		recovered.Store(true)
		if got, err := c.Get(WithTenant(t.Context(), "acme"), "7"); err != nil || got.UserID != "7" {
			t.Errorf("Get(after a hung fetch) = %+v, %v; want user 7, nil", got, err)
		}
	})
}

// A panic that escapes ends the test process, so the check runs in a process of
// its own and the other tests keep their results.
func TestGetFetchPanics(t *testing.T) {
	const child = "GOLDEN_PROFILE_PANIC"
	if os.Getenv(child) == "" {
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestGetFetchPanics$", "-test.count=1")
		cmd.Env = append(os.Environ(), child+"=1", "GORACE=atexit_sleep_ms=0")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("Get with a Fetch that panics: %v\n%s", err, out)
		}
		return
	}
	synctest.Test(t, func(t *testing.T) {
		var calls atomic.Int32
		c := New(func(ctx context.Context, userID string) (Profile, error) {
			if calls.Add(1) == 1 {
				time.Sleep(time.Second)
				panic("unexpected answer")
			}
			return Profile{Tenant: TenantOf(ctx), UserID: userID}, nil
		}, time.Minute)
		ctx := WithTenant(t.Context(), "acme")
		errs := make([]error, 5)
		var wg sync.WaitGroup
		for i := range errs {
			wg.Go(func() { _, errs[i] = c.Get(ctx, "7") })
		}
		wg.Wait()
		for i, err := range errs {
			if err == nil {
				t.Errorf("caller %d of a fetch that panicked got a nil error", i)
			}
		}
		if got, err := c.Get(ctx, "7"); err != nil || got.UserID != "7" || calls.Load() != 2 {
			t.Errorf("Get(after the panic) = %+v, %v with %d fetches; want user 7 from a second fetch", got, err, calls.Load())
		}
	})
}
