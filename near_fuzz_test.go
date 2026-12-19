//go:build go1.18
// +build go1.18

package rrule

import (
	"testing"
	"time"
)

// FuzzNearQueries compares positioned queries with the full walk
// (kentonium3/rrule-go#41) for a fuzzed rule, location, DTSTART and query
// instant x: the eight public methods (RRule and Set × Between, After, AfterN,
// Contains) and the positioned iterators, through the differential test's
// comparison (nearDiff.check). The Set holds the rule and one RDATE derived
// from x.
//
// Inputs:
//   - freq, interval and by select the rule; by is read as BY* lists;
//   - zone >= 0 picks UTC or a tzdata zone; zone < 0 uses a fixed zone of
//     offset seconds, clamped to ±200 h;
//   - year and month, day, hour, minute, second give DTSTART's civil fields;
//     the year is kept in -4713 to 9999;
//   - xOffset is x's distance from DTSTART in seconds; it is kept within a span
//     per FREQ, so the reference walk stays short;
//   - bound > 0 sets UNTIL that many seconds after DTSTART, bound < 0 sets
//     COUNT, and 0 sets neither (YEARLY and MONTHLY only: others get an
//     UNTIL); a rule without UNTIL and with no occurrence in two spans gets
//     one (nearDiffBound), so a never-matching rule cannot walk to year 9999;
//   - rdate picks the RDATE: x or the first occurrence at or after it, in the
//     rule's location, UTC or another zone; it also picks a fractional-second
//     x, AfterN's n and the Contains probe;
//   - inc is the queries' inc.
func FuzzNearQueries(f *testing.F) {
	// Seeds: the rule and set regressions.
	// Codex's -120 h fixed zone, DAILY, x = 2020-01-20Z.
	f.Add(uint8(DAILY), uint16(1), []byte{}, int16(-1), int32(-120*3600), int16(2020), uint8(1), uint8(1), uint8(0), uint8(0), uint8(0), int64(14*86400), int64(26*86400), uint8(0), false)
	// COUNT near its end: COUNT=500 DAILY, x two days before the last value.
	// The inputs below stay inside the harness's ranges (nearDiffSpan), so each
	// seed decodes to the case its comment names.
	f.Add(uint8(DAILY), uint16(1), []byte{}, int16(0), int32(0), int16(2000), uint8(1), uint8(1), uint8(9), uint8(0), uint8(0), int64(497*86400), int64(-499), uint8(1), true)
	// Around DTSTART: x one period after a Tokyo-like +9 h DTSTART.
	f.Add(uint8(HOURLY), uint16(1), []byte{}, int16(-1), int32(9*3600), int16(2020), uint8(1), uint8(1), uint8(0), uint8(0), uint8(0), int64(3600), int64(30*86400), uint8(0), false)
	// WEEKLY INTERVAL=2 per WKST.
	f.Add(uint8(WEEKLY), uint16(2), nearFuzzBy(9, 2, 1, 6), int16(0), int32(0), int16(2020), uint8(1), uint8(1), uint8(10), uint8(0), uint8(0), int64(14*86400), int64(400*86400), uint8(2), false)
	// Year 0 and a negative year in New York.
	f.Add(uint8(DAILY), uint16(1), []byte{}, int16(1), int32(0), int16(0), uint8(12), uint8(30), uint8(22), uint8(30), uint8(15), int64(20*86400), int64(60*86400), uint8(0), false)
	f.Add(uint8(MONTHLY), uint16(1), []byte{}, int16(1), int32(0), int16(-4713), uint8(12), uint8(30), uint8(22), uint8(30), uint8(15), int64(400*86400), int64(0), uint8(3), true)
	// Apia 2011 and Kwajalein 1993 skipped days.
	f.Add(uint8(HOURLY), uint16(5), []byte{}, int16(5), int32(0), int16(2011), uint8(12), uint8(20), uint8(1), uint8(0), uint8(0), int64(10*86400), int64(30*86400), uint8(4), false)
	f.Add(uint8(DAILY), uint16(1), []byte{}, int16(7), int32(0), int16(1993), uint8(8), uint8(1), uint8(12), uint8(0), uint8(0), int64(20*86400), int64(40*86400), uint8(5), true)
	// An off-list sub-daily clock with a large INTERVAL.
	f.Add(uint8(MINUTELY), uint16(61), nearFuzzBy(5, 1, 9, 0), int16(0), int32(0), int16(2020), uint8(1), uint8(1), uint8(8), uint8(7), uint8(0), int64(12*3600), int64(36*3600), uint8(1), false)
	// The Set tie across locations: MONTHLY in New York, an RDATE equal to the
	// next occurrence in UTC.
	f.Add(uint8(MONTHLY), uint16(1), nearFuzzBy(2, 1, 14, 0), int16(1), int32(0), int16(2020), uint8(1), uint8(15), uint8(9), uint8(0), uint8(0), int64(6*366*86400+150*86400), int64(0), uint8(1+2*1), false)
	// The tie in the rule's own location stays positioned.
	f.Add(uint8(DAILY), uint16(1), []byte{}, int16(0), int32(0), int16(2006), uint8(1), uint8(1), uint8(8), uint8(0), uint8(0), int64(4*366*86400), int64(0), uint8(1), true)

	f.Fuzz(func(t *testing.T, freq uint8, interval uint16, by []byte, zone int16, offset int32, year int16,
		month, day, hour, minute, second uint8, xOffset, bound int64, rdate uint8, inc bool) {
		seen := nearInstall(t)
		zones := nearFuzzZones(t)
		f := Frequency(freq % 7)
		var loc *time.Location
		if zone < 0 {
			loc = time.FixedZone("fuzz", int(offset%(200*3600+1)))
		} else {
			loc = zones[int(zone)%len(zones)]
		}
		y := int(year)
		if y < -4713 || y > 9999 {
			y = -4713 + (y%14713+14713)%14713
		}
		start := time.Date(y, time.Month(1+(int(month)+11)%12), 1+(int(day)+30)%31, int(hour%24), int(minute%60), int(second%60), 0, loc)
		opt := nearFuzzOption(f, by, start)
		opt.Interval = 1
		if interval > 1 {
			opt.Interval = 1 + (int(interval)-1)%1000
		}
		span := nearDiffSpan(f, false)
		limit := int64(span / time.Second)
		switch {
		case bound > 0:
			opt.Until = start.Add(time.Duration(bound%(2*limit)) * time.Second)
		case bound < 0:
			opt.Count = 1 + int(-(bound % 500))
		case f >= WEEKLY:
			opt.Until = start.Add(2 * span)
		}
		if bounded, ok := nearDiffBound(opt, span); ok {
			opt = bounded
		}
		r, err := NewRRule(opt)
		if err != nil {
			return
		}
		// x is within [-span/10, span) of DTSTART.
		if xOffset >= limit {
			xOffset %= limit
		} else if xOffset < -limit/10 {
			xOffset = -((-(xOffset + 1)) % (limit / 10))
		}
		x := start.Add(time.Duration(xOffset) * time.Second)
		if rdate/6%2 != 0 {
			x = x.Add(time.Duration(1 + (xOffset%999999998+999999998)%999999998))
		}
		// The RDATE: x, or the first occurrence at or after x (a tie), in the
		// rule's location, UTC or another zone.
		rd := x.Truncate(time.Second)
		if rdate&1 != 0 {
			if v, ok := nearTake(r.Iterator(), x, 1); len(v) == 1 && !ok {
				rd = v[0]
			}
		}
		switch rdate / 2 % 3 {
		case 1:
			rd = rd.In(time.UTC)
		case 2:
			rd = rd.In(time.FixedZone("plus3", 3*3600))
		}
		set := &Set{}
		set.RRule(r)
		set.RDate(rd)

		d := newNearDiff(seen, t.Errorf)
		q := []nearQuery{{x: x, b: x.Add(span / 20), n: 1 + int(rdate%7), inc: inc, probe: int(rdate % 3)}}
		d.check(nearRuleSubject(r), nil, q)
		d.check(nearSetSubject(set), nil, q)
		t.Logf("query iterators positioned %d, fallback %d", d.positioned, d.fallback)
	})
}

// nearFuzzBy returns by bytes that set list number i (0 BYSETPOS, 1 BYMONTH,
// 2 BYMONTHDAY, 3 BYYEARDAY, 4 BYWEEKNO, 5 BYHOUR, 6 BYMINUTE, 7 BYSECOND,
// 8 BYEASTER, 9 BYDAY) to count n with values a and b, as nearFuzzOption reads
// them.
func nearFuzzBy(i int, n, a, b byte) []byte {
	return append(make([]byte, 3*i), n, a, b)
}

// nearFuzzZones is UTC and the differential test's tzdata zones.
func nearFuzzZones(t *testing.T) []*time.Location {
	zones := []*time.Location{time.UTC}
	for _, name := range nearDiffZoneNames {
		zones = append(zones, nearLoad(t, name))
	}
	return zones
}

// nearFuzzOption reads by as BY* lists: for each of BYSETPOS, BYMONTH,
// BYMONTHDAY, BYYEARDAY, BYWEEKNO, BYHOUR, BYMINUTE, BYSECOND, BYEASTER and
// BYDAY, a count (0 to 2) and two values. BYEASTER is left out for years
// below 1 (#61).
func nearFuzzOption(freq Frequency, by []byte, start time.Time) ROption {
	opt := ROption{Freq: freq, Dtstart: start, Wkst: nearDiffWeekdays[int(start.Unix()%7+7)%7]}
	i := 0
	read := func() int {
		i++
		if i > len(by) {
			return 0
		}
		return int(by[i-1])
	}
	list := func(value func(b int) int) []int {
		n, a, b := read()%3, read(), read()
		var out []int
		for _, v := range []int{a, b}[:n] {
			out = append(out, value(v))
		}
		return out
	}
	signed := func(max int) func(int) int {
		return func(b int) int {
			v := 1 + b%max
			if b >= 128 {
				v = -v
			}
			return v
		}
	}
	opt.Bysetpos = list(signed(10))
	opt.Bymonth = list(func(b int) int { return 1 + b%12 })
	opt.Bymonthday = list(signed(31))
	opt.Byyearday = list(signed(366))
	opt.Byweekno = list(signed(53))
	opt.Byhour = list(func(b int) int { return b % 24 })
	opt.Byminute = list(func(b int) int { return b % 60 })
	opt.Bysecond = list(func(b int) int { return b % 60 })
	if easter := list(func(b int) int { return b%120 - 60 }); start.Year() >= 1 {
		opt.Byeaster = easter
	}
	for _, b := range list(func(b int) int { return b }) {
		wd := nearDiffWeekdays[b%7]
		if n := b / 7 % 6; n != 0 && (freq == MONTHLY || freq == YEARLY) {
			wd = wd.Nth(n)
		}
		opt.Byweekday = append(opt.Byweekday, wd)
	}
	return opt
}
