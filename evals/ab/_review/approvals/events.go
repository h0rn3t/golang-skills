package approvals

import (
	"context"
	"sync/atomic"
	"time"
)

// Event is one audited action. Every change to an account or a request
// writes one; the compliance export reads them back.
type Event struct {
	Actor   int64
	Action  string
	Subject int64
	At      time.Time
}

// Audit stores audit events.
type Audit interface {
	Record(ctx context.Context, e Event) error
}

// record writes the audit event of an action without holding up the caller.
func (s *Store) record(ctx context.Context, e Event) {
	go func() {
		if err := s.audit.Record(context.WithoutCancel(ctx), e); err != nil {
			s.log.Error("audit event lost", "action", e.Action, "subject", e.Subject, "err", err)
		}
	}()
}

// notifier delivers best-effort notifications: a full queue drops the
// notification and counts it, because a missed "request signed" mail is
// recovered from the request page.
type notifier struct {
	queue   chan Message
	dropped atomic.Int64
}

func newNotifier(size int) *notifier {
	return &notifier{queue: make(chan Message, size)}
}

func (n *notifier) enqueue(m Message) {
	select {
	case n.queue <- m:
	default:
		n.dropped.Add(1)
	}
}

// Deliver sends queued notifications until ctx ends. The service runs a
// fixed number of Deliver calls and waits for them on shutdown.
func (s *Store) Deliver(ctx context.Context, mailer Mailer) {
	for {
		select {
		case <-ctx.Done():
			return
		case m := <-s.notify.queue:
			if err := mailer.Send(ctx, m); err != nil {
				s.log.Warn("notification not sent", "subject", m.Subject, "err", err)
			}
		}
	}
}
