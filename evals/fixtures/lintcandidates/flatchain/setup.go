// Package flatchain holds a flat chain of error checks: one step after
// another, no branch depending on another. go-linting keeps gocyclo at 30 so
// this shape passes; a candidate that reports it reports a shape the skills
// call fine.
package flatchain

import "fmt"

func step(n int) error {
	if n < 0 {
		return fmt.Errorf("step %d", n)
	}
	return nil
}

// Setup runs the start-up steps in order.
func Setup() error {
	if err := step(1); err != nil {
		return fmt.Errorf("config: %w", err)
	}
	if err := step(2); err != nil {
		return fmt.Errorf("logger: %w", err)
	}
	if err := step(3); err != nil {
		return fmt.Errorf("database: %w", err)
	}
	if err := step(4); err != nil {
		return fmt.Errorf("migrations: %w", err)
	}
	if err := step(5); err != nil {
		return fmt.Errorf("cache: %w", err)
	}
	if err := step(6); err != nil {
		return fmt.Errorf("queue: %w", err)
	}
	if err := step(7); err != nil {
		return fmt.Errorf("mailer: %w", err)
	}
	if err := step(8); err != nil {
		return fmt.Errorf("metrics: %w", err)
	}
	if err := step(9); err != nil {
		return fmt.Errorf("tracing: %w", err)
	}
	if err := step(10); err != nil {
		return fmt.Errorf("auth: %w", err)
	}
	if err := step(11); err != nil {
		return fmt.Errorf("sessions: %w", err)
	}
	if err := step(12); err != nil {
		return fmt.Errorf("templates: %w", err)
	}
	if err := step(13); err != nil {
		return fmt.Errorf("routes: %w", err)
	}
	if err := step(14); err != nil {
		return fmt.Errorf("workers: %w", err)
	}
	if err := step(15); err != nil {
		return fmt.Errorf("scheduler: %w", err)
	}
	if err := step(16); err != nil {
		return fmt.Errorf("health: %w", err)
	}
	if err := step(17); err != nil {
		return fmt.Errorf("listener: %w", err)
	}
	if err := step(18); err != nil {
		return fmt.Errorf("signals: %w", err)
	}
	return nil
}
