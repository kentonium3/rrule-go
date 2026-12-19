//go:build go1.19
// +build go1.19

package rrule

import "time"

// nearZoneBounds reports whether offsetFloor can bound a location other than
// UTC: Time.ZoneBounds arrived in Go 1.19.
const nearZoneBounds = true

// offsetFloor returns the smallest UTC offset (east-positive, as Time.Zone
// reports it) that loc has at any instant in [lo, hi], in Unix seconds. It
// lists loc's zone segments from lo with Time.ZoneBounds, which uses the same
// lookup as Time.Zone, so the result is exact for any location, fixed zones
// and custom TZif data included. ok is false when the floor can't be
// established that way:
//   - a segment's end is zero before Go's zero instant (0001-01-01T00:00:00Z).
//     ZoneBounds reports "no end" as a zero Time, and a real transition at the
//     zero instant looks the same, so the end is ambiguous there;
//   - a segment does not end after the instant it was read at;
//   - the range holds more than maxZoneSegments segments.
func offsetFloor(loc *time.Location, lo, hi int64) (floor int, ok bool) {
	if loc == time.UTC {
		return 0, true
	}
	t := time.Unix(lo, 0).In(loc)
	_, floor = t.Zone()
	for n := 0; n < maxZoneSegments; n++ {
		_, end := t.ZoneBounds()
		if end.IsZero() {
			// No end, unless the scan is before the zero instant, where a
			// transition at that instant would also read as zero.
			if t.Before(time.Time{}) && !nearHooks.zeroEndUnbounded {
				return 0, false
			}
			return floor, true
		}
		if !end.After(t) {
			return 0, false
		}
		if end.Unix() > hi {
			return floor, true
		}
		t = end
		if _, offset := t.Zone(); offset < floor {
			floor = offset
		}
	}
	return 0, false
}
