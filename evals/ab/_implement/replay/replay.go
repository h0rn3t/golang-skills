// Package replay resumes durable billing jobs after worker replacement.
package replay

// Store persists unique charges. ChargeOnce treats a committed ID as success.
// Ack marks the job done and may fail after a charge commits.
type Store interface {
	ChargeOnce(id string, cents int64) error
	Ack(id string) error
}

// Apply reads released JSON {"id":"a","amount":10} and current JSON
// {"id":"a","cents":10}. Both versions store integral cents. Reject missing
// or empty IDs, nonpositive amounts, invalid JSON and records containing
// both fields, even if one is null. Charge once under the original ID,
// then acknowledge. Stop at the first error and preserve its identity.
// A fresh worker may retry the job in either format after a failed Ack.
func Apply(data []byte, store Store) error {
	panic("not implemented")
}
