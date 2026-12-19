package rrule

import "time"

// Positioned queries (kentonium3/rrule-go#41). Between, After, AfterN and
// Contains read only values at or after their query instant x, so for an
// eligible rule they start the iterator at a period shortly before x instead
// of at DTSTART. The rule (conditions E1 to E6) and its proof are in
// docs/design.md; the invariants it relies on are listed
// on rIterator.

// nearHooks lets the regression tests of kentonium3/rrule-go#41 break or
// observe positioning. Its zero value, which production code never changes,
// leaves positioning as documented.
var nearHooks struct {
	// fixedMargin replaces the exact offset floor with a fixed 3-day margin,
	// the rule the research first tried. It is wrong for large offsets.
	fixedMargin bool
	// zeroEndUnbounded reads every zero zone-segment end as "no end", even
	// before Go's zero instant, where it is ambiguous (see offsetFloor).
	zeroEndUnbounded bool
	// observe, when set, is told whether each query iterator was positioned.
	observe func(positioned bool)
}

// maxZoneSegments bounds offsetFloor's scan. A location with more zone
// segments in the scanned range keeps the full walk.
const maxZoneSegments = 16384

// minNearYear keeps the full walk for a DTSTART before year -5,000,000. The
// iterator counts days to the end of year MAXYEAR in an int (daysRemaining),
// which overflows a 32-bit int for a year before about -5,869,000, and the
// full walk then stops early. Positioning must not differ from that, so it
// stays clear of the range. It also keeps every second count position computes
// far inside int64.
const minNearYear = -5000000

// nearEnd is the Unix second of the first instant after year MAXYEAR, in UTC.
// E5 compares seconds, so a far-off x never reaches a Year call.
var nearEnd = time.Date(MAXYEAR+1, time.January, 1, 0, 0, 0, 0, time.UTC).Unix()

// iteratorNear returns an iterator whose values at or after x are exactly the
// values of r.Iterator() at or after x, in the same order and with the same
// locations; values before x may be missing. When the rule is not eligible,
// the iterator starts at DTSTART and is r.Iterator()'s.
func (r *RRule) iteratorNear(x time.Time) Next {
	if r.empty {
		// E2: an empty rule yields nothing on either path.
		return emptyNext
	}
	iterator := &rIterator{}
	positioned := r.initIteratorAt(iterator, &x)
	if nearHooks.observe != nil {
		nearHooks.observe(positioned)
	}
	return iterator.next
}

// floorDiv is a / b rounded down, for b > 0.
func floorDiv(a, b int64) int64 {
	q := a / b
	if a%b != 0 && a < 0 {
		q--
	}
	return q
}

// position moves a new iterator's cursor, before its year tables are built,
// from DTSTART's period to period k of the rule's INTERVAL grid, when the rule
// is eligible at x. It reports whether it moved the cursor.
//
// Period k is the latest grid period, k >= 1 and a multiple of INTERVAL, whose
// unfiltered civil start S_k (read as UTC, as periodStart gives it) is at or
// before T = x - max(0, -minOffset). minOffset is the smallest UTC offset the
// location has in W = [Jan 1 of DTSTART's year - 2 days, x + 2 days]. Every
// candidate of an earlier period has a civil time before S_k and an instant of
// that civil time minus an offset sampled in W, so it is before x; the
// iterators then agree on every value at or after x (invariants on rIterator).
//
// The conditions, all checked here except E2 (see iteratorNear):
//
//	E1 no COUNT
//	E3 DTSTART before x (an early exit: E6 implies it)
//	E4 minOffset over W is known exactly (offsetFloor)
//	E5 T is in a year <= MAXYEAR
//	E6 the grid has a period k >= 1 with S_k <= T
func (iterator *rIterator) position(x time.Time) bool {
	r := iterator.ii.rrule
	if r.count != 0 || !r.dtstart.Before(x) {
		return false
	}
	a := r.anchor
	xs := x.Unix()
	// Out-of-range instants keep the full walk, so no sum below overflows. A
	// DTSTART after MAXYEAR has no period k with T in a year <= MAXYEAR.
	if a.year < minNearYear || a.year > MAXYEAR || xs > nearEnd+(1<<40) {
		return false
	}
	target := xs - 3*86400
	if !nearHooks.fixedMargin {
		lo := time.Date(a.year, time.January, 1, 0, 0, 0, 0, time.UTC).Unix() - 2*86400
		minOffset, ok := offsetFloor(r.dtstart.Location(), lo, xs+2*86400)
		if !ok || int64(minOffset) < -(1<<60) {
			return false
		}
		target = xs
		if minOffset < 0 {
			target += int64(minOffset)
		}
	}
	// anchor is DTSTART's civil fields read as UTC. Every S_k with k >= 1 is
	// after it, so a target at or before it has no eligible period.
	anchor := a.utc().Unix()
	if target <= anchor || target >= nearEnd { // E6 early exit, E5
		return false
	}
	t := time.Unix(target, 0).UTC()

	// The closed-form index per FREQ: span is the number of grid units from
	// period 0 to the unit holding T, and k = span rounded down to a multiple
	// of INTERVAL. Each case divides before it multiplies.
	interval := int64(r.interval)
	year, month, day := a.year, a.month, a.day
	hour, minute, second := a.hour, a.minute, a.second
	weekday := iterator.weekday
	switch r.freq {
	case YEARLY:
		span := int64(t.Year()) - int64(a.year)
		if interval > span {
			return false
		}
		year = a.year + int(span/interval*interval)
	case MONTHLY:
		span := int64(t.Year())*12 + int64(t.Month()) - (int64(a.year)*12 + int64(a.month))
		if interval > span {
			return false
		}
		months := int64(a.month) - 1 + span/interval*interval
		year = a.year + int(months/12)
		month = time.Month(months%12 + 1)
	case WEEKLY:
		// Period 0 is DTSTART's week, starting on WKST; advance steps from
		// there by 7*INTERVAL days.
		weekStart := floorDiv(anchor, 86400) - int64(pymod(iterator.weekday-r.wkst, 7))
		span := floorDiv(target, 86400) - weekStart
		if interval > span/7 {
			return false
		}
		days := weekStart + span/(7*interval)*(7*interval)
		year, month, day = time.Unix(days*86400, 0).UTC().Date()
		weekday = r.wkst
	case DAILY:
		days := floorDiv(anchor, 86400)
		span := floorDiv(target, 86400) - days
		if interval > span {
			return false
		}
		year, month, day = time.Unix((days+span/interval*interval)*86400, 0).UTC().Date()
	default:
		// HOURLY, MINUTELY and SECONDLY keep DTSTART's lower clock fields;
		// S_k truncates them, as periodStart does.
		unit := int64(1)
		if r.freq == HOURLY {
			unit = 3600
		} else if r.freq == MINUTELY {
			unit = 60
		}
		span := floorDiv(target, unit) - floorDiv(anchor, unit)
		if interval > span {
			return false
		}
		c := time.Unix(anchor+span/interval*interval*unit, 0).UTC()
		year, month, day = c.Date()
		hour, minute, second = c.Clock()
	}
	iterator.year, iterator.month, iterator.day = year, month, day
	iterator.hour, iterator.minute, iterator.second = hour, minute, second
	iterator.weekday = weekday
	return true
}
