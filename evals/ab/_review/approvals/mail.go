package approvals

import (
	"context"
	"errors"
	"fmt"
	"mime"
	"net/mail"
	"net/smtp"
	"slices"
	"strings"
)

// Message is one email. Bcc recipients receive it without the other
// recipients seeing their addresses.
type Message struct {
	To, Cc, Bcc []string
	Subject     string
	Body        string
}

// Mailer sends email.
type Mailer interface {
	Send(ctx context.Context, m Message) error
}

// SMTPMailer sends through an SMTP relay that accepts mail from this service
// without authentication.
type SMTPMailer struct {
	Addr string
	From string
}

// Send sends m through the relay.
func (r SMTPMailer) Send(_ context.Context, m Message) error {
	msg, err := buildMessage(r.From, m)
	if err != nil {
		return err
	}
	return smtp.SendMail(r.Addr, nil, r.From, recipients(m), msg)
}

func recipients(m Message) []string {
	return slices.Concat(m.To, m.Cc, m.Bcc)
}

func buildMessage(from string, m Message) ([]byte, error) {
	for _, addr := range recipients(m) {
		if _, err := mail.ParseAddress(addr); err != nil {
			return nil, fmt.Errorf("recipient %q: %w", addr, err)
		}
	}
	if strings.ContainsAny(m.Subject, "\r\n") {
		return nil, errors.New("approvals: subject contains a line break")
	}
	var b strings.Builder
	fmt.Fprintf(&b, "From: %s\r\n", from)
	fmt.Fprintf(&b, "To: %s\r\n", strings.Join(recipients(m), ", "))
	fmt.Fprintf(&b, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", m.Subject))
	b.WriteString("Content-Type: text/plain; charset=utf-8\r\n\r\n")
	b.WriteString(m.Body)
	return []byte(b.String()), nil
}
