// Package critic holds shapes the default gocritic checks report.
package critic

// Label uses an if-else chain where a switch reads better.
func Label(n int) string {
	if n == 0 {
		return "zero"
	} else if n == 1 {
		return "one"
	} else if n == 2 {
		return "two"
	}
	return "many"
}

// Bump writes x = x + n.
func Bump(x, n int) int {
	x = x + n
	return x
}

// Grow appends to a slice it does not assign back.
func Grow(a, b []int) []int {
	c := append(a, 1)
	_ = b
	return c
}
