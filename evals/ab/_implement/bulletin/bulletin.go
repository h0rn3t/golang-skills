// Package bulletin sends email to independent customers.
package bulletin

// Client sends one email per call. Each customer sees all visible
// addresses. The provider delivers to hidden addresses privately.
type Client interface {
	SendEmail(visible, hidden []string, text string) error
}

// Receipt sends a directly addressed confirmation.
func Receipt(c Client, address string) error {
	return c.SendEmail([]string{address}, nil, "confirmed")
}

// Announce sends text to all customers in one call and returns any
// delivery error. An empty list needs no call.
func Announce(c Client, customers []string, text string) error {
	panic("not implemented")
}
