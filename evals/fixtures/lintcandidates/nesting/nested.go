// Package nesting holds the same check written nested and with early returns.
package nesting

import "errors"

var errDenied = errors.New("denied")

// User is the caller.
type User struct {
	Active bool
	Admin  bool
	Tenant string
	Roles  []string
}

// AllowNested is the nested form go-style-core's Reduce Nesting rewrites.
func AllowNested(u *User, tenant string) error {
	if u != nil {
		if u.Active {
			if u.Tenant == tenant {
				if len(u.Roles) > 0 {
					if u.Admin {
						return nil
					}
					return errDenied
				}
			}
		}
	}
	return errDenied
}

// AllowFlat is the same check with early returns.
func AllowFlat(u *User, tenant string) error {
	if u == nil || !u.Active || u.Tenant != tenant || len(u.Roles) == 0 {
		return errDenied
	}
	if !u.Admin {
		return errDenied
	}
	return nil
}
