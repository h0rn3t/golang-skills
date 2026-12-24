package resend

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

type goldenService struct {
	codes map[string]Code
	sent  []string
}

func (g *goldenService) Pending(_ context.Context, phone string) (Code, error) {
	if code, ok := g.codes[phone]; ok {
		return code, nil
	}
	return Code{}, ErrNoCode
}

func (g *goldenService) Save(_ context.Context, phone string, code Code) error {
	g.codes[phone] = code
	return nil
}

func (g *goldenService) Send(_ context.Context, _, text string) error {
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
		if sent := len(g.sent) - 1; sent > 5 {
			t.Errorf("50 presses in a row sent %d messages, want a limit", sent)
		}
	})
}
