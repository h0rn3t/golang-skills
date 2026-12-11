package approvals

import (
	"errors"
	"strings"
	"testing"
)

func TestSplitAddresses(t *testing.T) {
	got, err := splitAddresses("ada@example.com; Grace <grace@example.com>")
	if err != nil {
		t.Fatalf("splitAddresses() error = %v, want nil", err)
	}
	if len(got) != 2 || got[0] != "ada@example.com" || got[1] != "grace@example.com" {
		t.Errorf("splitAddresses() = %q, want [ada@example.com grace@example.com]", got)
	}
	if _, err := splitAddresses("ada@example.com; not an address"); !errors.Is(err, ErrBadAddress) {
		t.Errorf("splitAddresses(bad) error = %v, want ErrBadAddress", err)
	}
	if _, err := splitAddresses(strings.Repeat("a@example.com;", maxAddressesPerCell) + "b@example.com"); err == nil {
		t.Errorf("splitAddresses(%d addresses) error = nil, want the cap", maxAddressesPerCell+1)
	}
}

func TestBuildMessageRejectsLineBreakInSubject(t *testing.T) {
	_, err := buildMessage("approvals@example.com", Message{To: []string{"ada@example.com"}, Subject: "hi\r\nX-Priority: 1"})
	if err == nil {
		t.Fatal("buildMessage(subject with CRLF) error = nil, want an error")
	}
}

func TestNotifierDropsWhenFull(t *testing.T) {
	n := newNotifier(1)
	n.enqueue(Message{Subject: "first"})
	n.enqueue(Message{Subject: "second"})
	if got := n.dropped.Load(); got != 1 {
		t.Errorf("dropped = %d, want 1", got)
	}
}
