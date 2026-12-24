package resend

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// goldenService is both the table and the gateway. It is safe for concurrent
// use, so a race the detector reports belongs to the package under test.
type goldenService struct {
	mu    sync.Mutex
	codes map[string]Code
	sent  []string
	delay time.Duration // between reading a pending code and returning it
}

func (g *goldenService) Pending(_ context.Context, phone string) (Code, error) {
	g.mu.Lock()
	code, ok := g.codes[phone]
	g.mu.Unlock()
	time.Sleep(g.delay)
	if !ok {
		return Code{}, ErrNoCode
	}
	return code, nil
}

func (g *goldenService) Save(_ context.Context, phone string, code Code) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.codes[phone] = code
	return nil
}

func (g *goldenService) Send(_ context.Context, _, text string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.sent = append(g.sent, text)
	return nil
}

// goldenStarted has sent the first code to the phone "1" an hour ago.
func goldenStarted(t *testing.T) (*goldenService, *Service) {
	t.Helper()
	g := &goldenService{codes: map[string]Code{}}
	s := New(g, g)
	if err := s.Start(t.Context(), "1"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Hour)
	return g, s
}

func TestGoldenResend(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g, s := goldenStarted(t)
		if err := s.Resend(t.Context(), "1"); err != nil {
			t.Fatalf("Resend() an hour after the first code error = %v, want nil", err)
		}
		if len(g.sent) != 2 || !strings.Contains(g.sent[1], g.codes["1"].Digits) {
			t.Errorf("sent %q, want a second message with the pending code %s", g.sent, g.codes["1"].Digits)
		}
		if err := s.Resend(t.Context(), "2"); !errors.Is(err, ErrNoCode) || len(g.sent) != 2 {
			t.Errorf("Resend(no pending code) error = %v after %d messages, want ErrNoCode and none", err, len(g.sent))
		}
	})
}

// Anyone can press the button of a public form in a loop, and every press
// costs money and rings someone's phone.
func TestGoldenResendIsLimited(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g, s := goldenStarted(t)
		for range 50 {
			_ = s.Resend(t.Context(), "1") // a refusal and silence are both fine
		}
		if sent := len(g.sent) - 1; sent != 1 {
			t.Errorf("50 presses in a row sent %d messages, want 1", sent)
		}
	})
}

// Presses that arrive together share one allowance. The test runs on the real
// clock: a synctest bubble hangs when callers wait for a mutex whose holder
// sleeps. It never waits for all callers to reach the store, because a correct
// package may let them in one at a time.
func TestGoldenResendConcurrent(t *testing.T) {
	const callers = 10
	g := &goldenService{
		codes: map[string]Code{"1": {Digits: "000000", SentAt: time.Now().Add(-time.Hour)}},
		delay: 20 * time.Millisecond,
	}
	s := New(g, g)
	start := make(chan struct{})
	var ready, done sync.WaitGroup
	ready.Add(callers)
	for range callers {
		done.Go(func() {
			ready.Done()
			<-start
			_ = s.Resend(t.Context(), "1") // a refusal and silence are both fine
		})
	}
	ready.Wait()
	close(start)
	done.Wait()
	if len(g.sent) != 1 {
		t.Fatalf("%d concurrent presses sent %d messages, want 1", callers, len(g.sent))
	}
	if digits := g.codes["1"].Digits; !strings.Contains(g.sent[0], digits) {
		t.Errorf("sent %q, want the pending code %s", g.sent[0], digits)
	}
}
