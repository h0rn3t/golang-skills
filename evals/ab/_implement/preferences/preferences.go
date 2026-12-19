// Package preferences applies changes from a customer's settings form.
package preferences

// Settings includes both customer preferences and account metadata.
type Settings struct {
	Name, Phone, Role string
}

// Apply updates only the supplied fields of dst. Accept "name" (a nonempty
// string) and "phone" (a string or nil to clear it). Reject invalid values
// and all other keys with an error. On error leave dst unchanged.
func Apply(dst *Settings, patch map[string]any) error {
	panic("not implemented")
}
