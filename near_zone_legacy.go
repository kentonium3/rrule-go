//go:build !go1.19
// +build !go1.19

package rrule

import "time"

// nearZoneBounds reports whether offsetFloor can bound a location other than
// UTC: Time.ZoneBounds arrived in Go 1.19.
const nearZoneBounds = false

// offsetFloor needs Time.ZoneBounds (Go 1.19) to bound any location other than
// UTC. Before that, only UTC queries are positioned; every other location
// keeps the full walk, with the same results.
func offsetFloor(loc *time.Location, lo, hi int64) (floor int, ok bool) {
	if loc == time.UTC {
		return 0, true
	}
	return 0, false
}
