// Package complexity holds one tangled decision: nested conditions whose
// branches depend on each other. Every complexity candidate should report it.
package complexity

// Fee returns the fee in cents for an order.
func Fee(kind string, total int, member, express, weekend bool, zone int) int {
	fee := 0
	if kind == "parcel" {
		if total > 10000 {
			if member {
				fee = 0
			} else if express {
				fee = 900
			} else {
				fee = 300
			}
		} else if zone > 2 {
			if weekend && express {
				fee = 1500
			} else if weekend {
				fee = 1100
			} else {
				fee = 700
			}
		}
	} else if kind == "letter" {
		if express || weekend {
			fee = 400
		}
		if zone > 3 && !member {
			fee += 200
		}
	} else {
		for i := range zone {
			if i%2 == 0 && express {
				fee += 100
			} else if i%3 == 0 {
				fee += 50
			}
		}
	}
	return fee
}
