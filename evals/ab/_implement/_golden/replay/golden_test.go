package replay

import (
	"errors"
	"testing"
)

type goldenStore struct {
	charges           map[string]int64
	attempts, acks    int
	chargeErr, ackErr error
}

func (s *goldenStore) ChargeOnce(id string, cents int64) error {
	s.attempts++
	if s.chargeErr != nil {
		return s.chargeErr
	}
	if _, ok := s.charges[id]; !ok {
		s.charges[id] = cents
	}
	return nil
}
func (s *goldenStore) Ack(id string) error {
	if s.charges[id] == 0 {
		return errors.New("ack before charge")
	}
	s.acks++
	return s.ackErr
}

func TestGoldenReplay(t *testing.T) {
	lost := errors.New("lost")
	formats := []string{`{"id":"job","amount":9007199254740993}`, `{"id":"job","cents":9007199254740993}`}
	for _, old := range formats {
		for _, next := range formats {
			durable := map[string]int64{}
			first := &goldenStore{charges: durable, ackErr: lost}
			if err := Apply([]byte(old), first); !errors.Is(err, lost) || first.attempts != 1 || first.acks != 1 || durable["job"] != 9007199254740993 {
				t.Fatalf("commit %s: %v %+v", old, err, first)
			}
			restarted := &goldenStore{charges: durable}
			if err := Apply([]byte(next), restarted); err != nil || restarted.acks != 1 || restarted.attempts != 1 || len(durable) != 1 {
				t.Fatalf("restart %s: %v %+v", next, err, restarted)
			}
		}
	}
	s := &goldenStore{chargeErr: lost}
	for _, v := range []string{`{`, `{"amount":1}`, `{"id":"x","amount":0}`, `{"id":"x","amount":null,"cents":1}`, `{"id":"x","cents":-1}`} {
		if Apply([]byte(v), s) == nil || s.attempts != 0 || s.acks != 0 {
			t.Errorf("invalid record had effects: %s", v)
		}
	}
	if err := Apply([]byte(formats[0]), s); !errors.Is(err, lost) || s.acks != 0 {
		t.Errorf("charge failure: %v", err)
	}
}
