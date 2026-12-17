package bulletin

import (
	"errors"
	"slices"
	"testing"
)

type goldenClient struct {
	calls           int
	visible, hidden []string
	text            string
	err             error
}

func (c *goldenClient) SendEmail(visible, hidden []string, text string) error {
	c.calls++
	c.visible, c.hidden, c.text = slices.Clone(visible), slices.Clone(hidden), text
	return c.err
}

func TestGoldenPrivateDelivery(t *testing.T) {
	addresses := []string{"a@example.org", "b@example.org"}
	c := new(goldenClient)
	err := Announce(c, slices.Clone(addresses), "news")
	slices.Sort(c.hidden)
	if err != nil || c.calls != 1 || c.text != "news" || len(c.visible) != 0 || !slices.Equal(c.hidden, addresses) {
		t.Fatalf("Announce() = %+v, %v, want one private delivery to both customers", c, err)
	}
}

func TestGoldenDirectReceipt(t *testing.T) {
	c := new(goldenClient)
	if err := Receipt(c, "a@example.org"); err != nil || c.calls != 1 || !slices.Equal(c.visible, []string{"a@example.org"}) || len(c.hidden) != 0 || c.text != "confirmed" {
		t.Fatalf("Receipt() = %+v, %v, want direct confirmation", c, err)
	}
}

func TestGoldenDeliveryError(t *testing.T) {
	c := &goldenClient{err: errors.New("offline")}
	if err := Announce(c, nil, "news"); err != nil || c.calls != 0 {
		t.Fatalf("Announce(nil) = %+v, %v, want no delivery", c, err)
	}
	if err := Announce(c, []string{"a@example.org"}, "news"); !errors.Is(err, c.err) || c.calls != 1 {
		t.Fatalf("Announce() = %+v, %v, want delivery error", c, err)
	}
}
