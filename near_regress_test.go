package rrule

import (
	"encoding/binary"
	"fmt"
	"os"
	"testing"
	"time"
)

// Deterministic regressions for positioned RRule queries (kentonium3/rrule-go#41).
//
// Each case compares Between, After, AfterN and Contains with the same helpers
// run over r.Iterator(), the full walk from DTSTART: by instant, Location()
// pointer, zone name and offset. Cases also state whether the query must be
// positioned or must fall back, which nearHooks.observe reports.
//
// RRULE_NEAR_RED selects a deliberately broken variant for a red run:
// "fixed-margin" (nearHooks.fixedMargin) or "zero-end"
// (nearHooks.zeroEndUnbounded).

type nearWant int

const (
	nearAny nearWant = iota
	nearPositioned
	nearFallback
)

func (w nearWant) String() string {
	switch w {
	case nearPositioned:
		return "positioned"
	case nearFallback:
		return "fallback"
	}
	return "any"
}

// nearInstall applies the red-run variant, if any, and records whether each
// query iterator was positioned. It restores nearHooks when the test ends.
func nearInstall(t *testing.T) *[]bool {
	t.Helper()
	saved := nearHooks
	t.Cleanup(func() { nearHooks = saved })
	switch os.Getenv("RRULE_NEAR_RED") {
	case "fixed-margin":
		nearHooks.fixedMargin = true
	case "zero-end":
		nearHooks.zeroEndUnbounded = true
	}
	var seen []bool
	nearHooks.observe = func(positioned bool) { seen = append(seen, positioned) }
	return &seen
}

func nearSame(a, b time.Time) bool {
	if !a.Equal(b) || a.IsZero() != b.IsZero() || a.Location() != b.Location() {
		return false
	}
	an, ao := a.Zone()
	bn, bo := b.Zone()
	return an == bn && ao == bo
}

func nearSameList(a, b []time.Time) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !nearSame(a[i], b[i]) {
			return false
		}
	}
	return true
}

// nearCheck runs the four queries at x against the full walk. Between spans
// [x, x+span]; AfterN asks for n values. want is checked for every query that
// built an iterator. Only UTC rules are positioned before Go 1.19.
func nearCheck(t *testing.T, seen *[]bool, name string, r *RRule, x time.Time, span time.Duration, n int, want nearWant) {
	t.Helper()
	if want == nearPositioned && !nearZoneBounds && r.dtstart.Location() != time.UTC {
		want = nearFallback
	}
	expect := func(query string) {
		t.Helper()
		got := *seen
		*seen = nil
		if want == nearAny {
			return
		}
		if len(got) != 1 {
			t.Errorf("%s: %s built %d query iterators, want 1 (%s)", name, query, len(got), want)
			return
		}
		if got[0] != (want == nearPositioned) {
			t.Errorf("%s: %s positioned = %v, want %s", name, query, got[0], want)
		}
	}
	*seen = nil
	if got, ref := r.Contains(x), isOccurrence(r.Iterator(), x); got != ref {
		t.Errorf("%s: Contains(%v) = %v, full walk %v", name, x, got, ref)
	}
	expect("Contains")
	for _, inc := range []bool{true, false} {
		if got, ref := r.After(x, inc), after(r.Iterator(), x, inc); !nearSame(got, ref) {
			t.Errorf("%s: After(%v, %v) = %v, full walk %v", name, x, inc, got, ref)
		}
		expect("After")
		if got, ref := r.AfterN(x, n, inc), afterN(r.Iterator(), x, n, inc); !nearSameList(got, ref) {
			t.Errorf("%s: AfterN(%v, %d, %v) = %v, full walk %v", name, x, n, inc, got, ref)
		}
		expect("AfterN")
		b := x.Add(span)
		if got, ref := r.Between(x, b, inc), between(r.Iterator(), x, b, inc); !nearSameList(got, ref) {
			t.Errorf("%s: Between(%v, %v, %v) = %v, full walk %v", name, x, b, inc, got, ref)
		}
		expect("Between")
	}
}

func nearRule(t *testing.T, opt ROption) *RRule {
	t.Helper()
	r, err := NewRRule(opt)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func nearLoad(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Skipf("tzdata zone %s not available: %v", name, err)
	}
	return loc
}

// nearTZif builds version-2 TZif data with the given zone offsets (seconds east
// of UTC) and transitions (Unix second, index into offsets). The first offset
// is used before the first transition when no transition names it.
func nearTZif(offsets []int32, when []int64, index []uint8) []byte {
	var b []byte
	u32 := func(v uint32) {
		var w [4]byte
		binary.BigEndian.PutUint32(w[:], v)
		b = append(b, w[:]...)
	}
	header := func(timecnt, typecnt int) {
		b = append(b, "TZif2"...)
		b = append(b, make([]byte, 15)...)
		for _, v := range []int{0, 0, 0, timecnt, typecnt, 2} {
			u32(uint32(v))
		}
	}
	// A minimal version-1 block, which version-2 readers skip.
	header(0, 1)
	b = append(b, 0, 0, 0, 0, 0, 0, 'Z', 0)
	header(len(when), len(offsets))
	for _, w := range when {
		var v [8]byte
		binary.BigEndian.PutUint64(v[:], uint64(w))
		b = append(b, v[:]...)
	}
	b = append(b, index...)
	for _, o := range offsets {
		u32(uint32(o))
		b = append(b, 0, 0)
	}
	b = append(b, 'Z', 0)
	return append(b, "\n\n"...)
}

func nearCustomZone(t *testing.T, name string, offsets []int32, when []int64, index []uint8) *time.Location {
	t.Helper()
	loc, err := time.LoadLocationFromTZData(name, nearTZif(offsets, when, index))
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

const nearDay = 24 * time.Hour

// Case 1: Codex's counterexample, a fixed zone 120 hours west of UTC. A fixed
// 3-day margin positions too late and misses 2020-01-20Z and 2020-01-21Z.
func TestNearFixedZoneMinus120h(t *testing.T) {
	seen := nearInstall(t)
	loc := time.FixedZone("minus120h", -120*3600)
	r := nearRule(t, ROption{Freq: DAILY, Dtstart: time.Date(2020, 1, 1, 0, 0, 0, 0, loc),
		Until: time.Date(2020, 2, 1, 0, 0, 0, 0, time.UTC)})
	x := time.Date(2020, 1, 20, 0, 0, 0, 0, time.UTC)

	if !r.Contains(x) {
		t.Errorf("Contains(%v) = false, want true", x)
	}
	if got, want := r.After(x, true), x; !got.Equal(want) {
		t.Errorf("After(x, true) = %v, want %v", got, want)
	}
	if got, want := r.After(x, false), x.Add(nearDay); !got.Equal(want) {
		t.Errorf("After(x, false) = %v, want %v", got, want)
	}
	if got := r.Between(x, x.Add(nearDay), true); len(got) != 2 || !got[0].Equal(x) || !got[1].Equal(x.Add(nearDay)) {
		t.Errorf("Between(x, x+24h, true) = %v, want [%v %v]", got, x, x.Add(nearDay))
	}
	nearCheck(t, seen, "minus120h", r, x, nearDay, 3, nearPositioned)
}

// Case 2: a custom zone whose only transition is at Go's zero instant, from
// offset 0 to -120 h. ZoneBounds reports that end as a zero Time, which also
// means "no end", so the floor is unknown and the query falls back.
func TestNearZeroEndCustomZone(t *testing.T) {
	seen := nearInstall(t)
	zero := time.Time{}.Unix()
	loc := nearCustomZone(t, "ZeroEnd", []int32{0, -120 * 3600}, []int64{zero}, []uint8{1})
	r := nearRule(t, ROption{Freq: DAILY, Dtstart: time.Date(0, 1, 1, 0, 0, 0, 0, loc),
		Until: time.Date(1, 2, 1, 0, 0, 0, 0, time.UTC)})
	x := time.Date(1, 1, 20, 0, 0, 0, 0, time.UTC)
	nearCheck(t, seen, "zero-end", r, x, nearDay, 3, nearFallback)
	if ref := after(r.Iterator(), x, true); !ref.Equal(x) {
		t.Errorf("full walk After(x, true) = %v, want %v", ref, x)
	}
}

// Case 3: COUNT depends on every earlier occurrence, so a COUNT rule keeps the
// full walk.
func TestNearCount(t *testing.T) {
	seen := nearInstall(t)
	start := time.Date(2000, 1, 1, 9, 0, 0, 0, time.UTC)
	r := nearRule(t, ROption{Freq: DAILY, Dtstart: start, Count: 10000})
	last := start.AddDate(0, 0, 9999)
	if got := r.After(last.Add(-time.Hour), true); !got.Equal(last) {
		t.Errorf("After near the end = %v, want the 10,000th occurrence %v", got, last)
	}
	nearCheck(t, seen, "count/near-end", r, last.AddDate(0, 0, -2), 5*nearDay, 4, nearFallback)
	nearCheck(t, seen, "count/past-end", r, last.Add(time.Second), nearDay, 2, nearFallback)
}

// A DTSTART before minNearYear keeps the full walk. On a 32-bit int the full
// walk's day count overflows near year -6,000,000 and it stops after DTSTART;
// positioning there would add occurrences (found in review).
func TestNearIntRange(t *testing.T) {
	seen := nearInstall(t)
	for _, year := range []int{-6000000, minNearYear - 1} {
		start := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
		r := nearRule(t, ROption{Freq: DAILY, Dtstart: start, Until: start.AddDate(0, 0, 9)})
		nearCheck(t, seen, fmt.Sprintf("int-range/%d", year), r, start.AddDate(0, 0, 2), 3*nearDay, 2, nearFallback)
	}
	start := time.Date(minNearYear, 1, 1, 0, 0, 0, 0, time.UTC)
	r := nearRule(t, ROption{Freq: DAILY, Dtstart: start, Until: start.AddDate(0, 0, 9)})
	nearCheck(t, seen, "int-range/min", r, start.AddDate(0, 0, 2), 3*nearDay, 2, nearPositioned)
}

// Case 4: a query at DTSTART, before it, or so close after it that the period
// to start from is DTSTART's own keeps the full walk.
func TestNearAroundDTStart(t *testing.T) {
	seen := nearInstall(t)
	tokyo := nearLoad(t, "Asia/Tokyo")
	utcStart := time.Date(2020, 1, 1, 10, 0, 0, 0, time.UTC)
	daily := nearRule(t, ROption{Freq: DAILY, Dtstart: utcStart})
	nearCheck(t, seen, "daily/at", daily, utcStart, 3*nearDay, 3, nearFallback)
	nearCheck(t, seen, "daily/before", daily, utcStart.AddDate(-1, 0, 0), 3*nearDay, 3, nearFallback)
	nearCheck(t, seen, "daily/+1s", daily, utcStart.Add(time.Second), 3*nearDay, 3, nearFallback)
	// One period after DTSTART. East of UTC the margin is 0, so T is x read
	// as UTC, which is 9 hours before x's Tokyo clock: k would be 0.
	tokyoStart := time.Date(2020, 1, 1, 0, 0, 0, 0, tokyo)
	hourly := nearRule(t, ROption{Freq: HOURLY, Dtstart: tokyoStart})
	nearCheck(t, seen, "hourly-tokyo/+1h", hourly, tokyoStart.Add(time.Hour), 3*time.Hour, 3, nearFallback)
	nearCheck(t, seen, "hourly-tokyo/+1d", hourly, tokyoStart.Add(nearDay), 3*time.Hour, 3, nearPositioned)
	weekly := nearRule(t, ROption{Freq: WEEKLY, Dtstart: utcStart, Interval: 2})
	nearCheck(t, seen, "weekly2/+1w", weekly, utcStart.AddDate(0, 0, 7), 20*nearDay, 3, nearFallback)
	nearCheck(t, seen, "weekly2/+2w", weekly, utcStart.AddDate(0, 0, 14), 20*nearDay, 3, nearPositioned)
}

// Case 5: year 9999. A query whose target is beyond 9999-12-31 keeps the full
// walk, which ends at MAXYEAR.
func TestNearYear9999(t *testing.T) {
	seen := nearInstall(t)
	start := time.Date(9999, 12, 1, 12, 0, 0, 0, time.UTC)
	r := nearRule(t, ROption{Freq: DAILY, Dtstart: start, Until: time.Date(10001, 1, 1, 0, 0, 0, 0, time.UTC)})
	nearCheck(t, seen, "beyond-9999", r, time.Date(10000, 1, 5, 0, 0, 0, 0, time.UTC), 3*nearDay, 3, nearFallback)
	nearCheck(t, seen, "in-9999", r, time.Date(9999, 12, 29, 0, 0, 0, 0, time.UTC), 5*nearDay, 5, nearPositioned)
	nearCheck(t, seen, "beyond-max-time", r, time.Unix(1<<62, 0), nearDay, 1, nearFallback)
}

// Case 6: INTERVAL = max int never overflows the period arithmetic. A large
// but reachable INTERVAL is still positioned.
func TestNearLargeInterval(t *testing.T) {
	seen := nearInstall(t)
	start := time.Date(2020, 1, 1, 9, 0, 0, 0, time.UTC)
	x := time.Date(2030, 6, 1, 0, 0, 0, 0, time.UTC)
	for _, freq := range []Frequency{YEARLY, MONTHLY, WEEKLY, DAILY, HOURLY, MINUTELY, SECONDLY} {
		r := nearRule(t, ROption{Freq: freq, Dtstart: start, Interval: maxInt})
		nearCheck(t, seen, "maxint/"+freq.String(), r, x, 400*nearDay, 2, nearFallback)
	}
	r := nearRule(t, ROption{Freq: DAILY, Dtstart: start, Interval: 1000})
	nearCheck(t, seen, "daily-1000", r, x, 2000*nearDay, 2, nearPositioned)
}

// Case 7: year-0 and negative-year DTSTARTs for every FREQ (BYEASTER is left
// out: #61). In a fixed zone the scan starts before Go's zero instant, where
// the zone's zero end is ambiguous, so those queries fall back.
func TestNearYears(t *testing.T) {
	seen := nearInstall(t)
	ny := nearLoad(t, "America/New_York")
	fixed := time.FixedZone("plus3", 3*3600)
	spans := map[Frequency]time.Duration{
		YEARLY: 3 * 366 * nearDay, MONTHLY: 100 * nearDay, WEEKLY: 30 * nearDay, DAILY: 5 * nearDay,
		HOURLY: 12 * time.Hour, MINUTELY: 2 * time.Hour, SECONDLY: 10 * time.Minute,
	}
	offsets := map[Frequency]time.Duration{
		YEARLY: 7 * 366 * nearDay, MONTHLY: 400 * nearDay, WEEKLY: 60 * nearDay, DAILY: 20 * nearDay,
		HOURLY: 3 * nearDay, MINUTELY: 2 * nearDay, SECONDLY: nearDay + time.Hour,
	}
	for _, year := range []int{0, -1, -4, -101, -400, -4713} {
		for _, freq := range []Frequency{YEARLY, MONTHLY, WEEKLY, DAILY, HOURLY, MINUTELY, SECONDLY} {
			for _, loc := range []*time.Location{time.UTC, ny, fixed} {
				start := time.Date(year, 12, 30, 22, 30, 15, 0, loc)
				opt := ROption{Freq: freq, Dtstart: start}
				switch freq {
				case YEARLY:
					opt.Bymonth = []int{2, 12}
					opt.Bymonthday = []int{29, 30, -1}
				case MONTHLY:
					opt.Byweekday = []Weekday{MO.Nth(1), FR.Nth(-1)}
				case WEEKLY:
					opt.Interval = 2
					opt.Byweekday = []Weekday{TU, SU}
				case HOURLY:
					opt.Interval = 5
				case MINUTELY:
					opt.Interval = 7
					opt.Byhour = []int{1, 23}
				case SECONDLY:
					opt.Interval = 13
					opt.Byminute = []int{0, 30}
				}
				r := nearRule(t, opt)
				want := nearPositioned
				if loc == fixed {
					want = nearFallback
				}
				name := freq.String() + "/" + loc.String()
				nearCheck(t, seen, name, r, start.Add(offsets[freq]), spans[freq], 4, want)
			}
		}
	}
}

// Case 8: WEEKLY under each WKST with INTERVAL 2 and 3. The period grid starts
// at DTSTART's week, aligned to WKST, as advance moves it.
func TestNearWeeklyWkst(t *testing.T) {
	seen := nearInstall(t)
	ny := nearLoad(t, "America/New_York")
	start := time.Date(2020, 1, 1, 9, 0, 0, 0, ny) // a Wednesday
	for _, wkst := range []Weekday{MO, TU, WE, TH, FR, SA, SU} {
		for _, interval := range []int{2, 3} {
			r := nearRule(t, ROption{Freq: WEEKLY, Dtstart: start, Interval: interval, Wkst: wkst,
				Byweekday: []Weekday{MO, TH, SU}})
			for _, x := range []time.Time{
				time.Date(2023, 5, 17, 0, 0, 0, 0, ny),
				time.Date(2023, 5, 21, 23, 0, 0, 0, ny),
				time.Date(2024, 3, 10, 3, 0, 0, 0, ny),
			} {
				nearCheck(t, seen, "weekly/"+wkst.String(), r, x, 30*nearDay, 6, nearPositioned)
			}
		}
	}
}

// Case 9: a sub-daily DTSTART clock outside the BY lists, and a sub-daily rule
// whose BY list is never reached, with UNTIL.
func TestNearOffListClock(t *testing.T) {
	seen := nearInstall(t)
	start := time.Date(2020, 1, 1, 3, 0, 0, 0, time.UTC)
	x := time.Date(2022, 2, 3, 4, 5, 6, 0, time.UTC)
	hourly := nearRule(t, ROption{Freq: HOURLY, Dtstart: start, Byhour: []int{9, 17}})
	nearCheck(t, seen, "hourly-off-list", hourly, x, 3*nearDay, 5, nearPositioned)
	hourly5 := nearRule(t, ROption{Freq: HOURLY, Dtstart: start, Interval: 5, Byhour: []int{9}})
	nearCheck(t, seen, "hourly5-off-list", hourly5, x, 10*nearDay, 3, nearPositioned)
	never := nearRule(t, ROption{Freq: MINUTELY, Dtstart: start, Interval: 60, Byminute: []int{30},
		Until: time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC)})
	nearCheck(t, seen, "minutely-unreachable", never, x, 3*nearDay, 3, nearPositioned)
}

// Case 10: days a zone skipped. Apia skipped 2011-12-30 and Kwajalein skipped
// 1993-08-21; queries are within 2 days of the skip.
func TestNearSkippedDays(t *testing.T) {
	seen := nearInstall(t)
	for _, tc := range []struct {
		zone string
		skip time.Time // midnight of the skipped civil day, in UTC digits
	}{
		{"Pacific/Apia", time.Date(2011, 12, 30, 0, 0, 0, 0, time.UTC)},
		{"Pacific/Kwajalein", time.Date(1993, 8, 21, 0, 0, 0, 0, time.UTC)},
	} {
		loc := nearLoad(t, tc.zone)
		y, m, d := tc.skip.Date()
		start := time.Date(y, m, d-20, 9, 30, 0, 0, loc)
		daily := nearRule(t, ROption{Freq: DAILY, Dtstart: start})
		hourly := nearRule(t, ROption{Freq: HOURLY, Dtstart: start, Interval: 7})
		for hours := -48; hours <= 48; hours += 6 {
			x := time.Date(y, m, d, 0, 0, 0, 0, loc).Add(time.Duration(hours) * time.Hour)
			nearCheck(t, seen, tc.zone+"/daily", daily, x, 4*nearDay, 4, nearPositioned)
			nearCheck(t, seen, tc.zone+"/hourly", hourly, x, 2*nearDay, 6, nearPositioned)
		}
	}
}

// Case 11: a parsed DTSTART inside a DST gap, queried years later around
// later transitions.
func TestNearParsedGapDTStart(t *testing.T) {
	seen := nearInstall(t)
	ny := nearLoad(t, "America/New_York")
	r, err := Parser{Lenient: true}.RRule("DTSTART;TZID=America/New_York:20200308T023000\nRRULE:FREQ=DAILY")
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range []time.Time{
		time.Date(2023, 3, 11, 12, 0, 0, 0, ny),
		time.Date(2023, 3, 12, 2, 30, 0, 0, time.UTC),
		time.Date(2023, 3, 12, 6, 30, 0, 0, time.UTC),
		time.Date(2023, 11, 4, 23, 0, 0, 0, ny),
	} {
		nearCheck(t, seen, "parsed-gap", r, x, 3*nearDay, 4, nearPositioned)
	}
}

// Case 12: W's endpoints, a first-zone (LMT) lookup, and the segment cap.
func TestNearZoneWindow(t *testing.T) {
	seen := nearInstall(t)
	if nearZoneBounds {
		// A transition exactly at hi is in W; one exactly at lo hides the
		// offset before it.
		lo := time.Date(2019, 12, 30, 0, 0, 0, 0, time.UTC).Unix()
		hi := time.Date(2020, 6, 3, 0, 0, 0, 0, time.UTC).Unix()
		loc := nearCustomZone(t, "Edges", []int32{-7 * 3600, -2 * 3600, -9 * 3600},
			[]int64{lo, hi}, []uint8{1, 2})
		if floor, ok := offsetFloor(loc, lo, hi); !ok || floor != -9*3600 {
			t.Errorf("offsetFloor(lo, hi) = %d, %v; want %d, true", floor, ok, -9*3600)
		}
		if floor, ok := offsetFloor(loc, lo, hi-1); !ok || floor != -2*3600 {
			t.Errorf("offsetFloor(lo, hi-1) = %d, %v; want %d, true", floor, ok, -2*3600)
		}
		if floor, ok := offsetFloor(loc, lo-1, hi-1); !ok || floor != -7*3600 {
			t.Errorf("offsetFloor(lo-1, hi-1) = %d, %v; want %d, true", floor, ok, -7*3600)
		}
		r := nearRule(t, ROption{Freq: HOURLY, Dtstart: time.Date(2020, 1, 1, 0, 0, 0, 0, loc), Interval: 5})
		for _, x := range []time.Time{time.Unix(hi, 0).Add(-2 * nearDay), time.Unix(hi, 0), time.Unix(lo, 0).Add(10 * nearDay)} {
			nearCheck(t, seen, "edges", r, x, 2*nearDay, 4, nearPositioned)
		}
	}

	// A DTSTART before New York's 1883 transition is read in LMT, the zone
	// before the first transition.
	ny := nearLoad(t, "America/New_York")
	lmt := nearRule(t, ROption{Freq: DAILY, Dtstart: time.Date(1850, 3, 1, 0, 0, 0, 0, ny)})
	nearCheck(t, seen, "lmt", lmt, time.Date(1850, 6, 1, 0, 0, 0, 0, ny), 3*nearDay, 3, nearPositioned)
	nearCheck(t, seen, "lmt/1883", lmt, time.Date(1883, 11, 18, 12, 0, 0, 0, time.UTC), 3*nearDay, 3, nearPositioned)

	// More zone segments in W than the cap: the query falls back.
	const changes = maxZoneSegments + 16
	first := time.Date(2000, 1, 1, 12, 0, 0, 0, time.UTC).Unix()
	when := make([]int64, changes)
	index := make([]uint8, changes)
	for i := range when {
		when[i] = first + int64(i)*86400
		index[i] = uint8(1 - i%2)
	}
	dense := nearCustomZone(t, "Dense", []int32{0, -3600}, when, index)
	r := nearRule(t, ROption{Freq: DAILY, Dtstart: time.Date(2000, 1, 1, 0, 0, 0, 0, dense)})
	past := time.Unix(first+changes*86400, 0)
	nearCheck(t, seen, "cap", r, past, 3*nearDay, 3, nearFallback)
	within := time.Unix(first+(maxZoneSegments-100)*86400, 0)
	nearCheck(t, seen, "under-cap", r, within, 3*nearDay, 3, nearPositioned)
}

// Case 13: a sub-daily rule with a large INTERVAL whose matching clock comes
// round once in about 236 years.
func TestNearSubDailyLargeInterval(t *testing.T) {
	seen := nearInstall(t)
	r := nearRule(t, ROption{Freq: SECONDLY, Dtstart: time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC),
		Interval: 86401, Byhour: []int{23}, Byminute: []int{59}, Bysecond: []int{59}})
	x := time.Date(2001, 7, 1, 0, 0, 0, 0, time.UTC)
	begin := time.Now()
	got := r.After(x, true)
	t.Logf("After(%v) = %v in %v", x, got, time.Since(begin))
	*seen = nil
	nearCheck(t, seen, "secondly-86401", r, x, 250*365*nearDay, 2, nearPositioned)
}

// Case 14: AfterN with n <= 0 builds no iterator, and a fractional-second x
// is compared as given in both inc modes.
func TestNearAfterNAndFractionalX(t *testing.T) {
	seen := nearInstall(t)
	ny := nearLoad(t, "America/New_York")
	r := nearRule(t, ROption{Freq: DAILY, Dtstart: time.Date(2020, 1, 1, 9, 0, 0, 0, ny)})
	x := time.Date(2024, 5, 6, 9, 0, 0, 0, ny)
	for _, n := range []int{0, -1} {
		if got := r.AfterN(x, n, true); got == nil || len(got) != 0 {
			t.Errorf("AfterN(x, %d, true) = %#v, want an empty slice", n, got)
		}
	}
	if len(*seen) != 0 {
		t.Errorf("AfterN with n <= 0 built %d query iterators, want 0", len(*seen))
	}
	frac := x.Add(500 * time.Millisecond)
	nearCheck(t, seen, "fractional", r, frac, 3*nearDay, 3, nearPositioned)
	nearCheck(t, seen, "fractional-before", r, x.Add(-500*time.Millisecond), 3*nearDay, 3, nearPositioned)
	utc := nearRule(t, ROption{Freq: HOURLY, Dtstart: time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)})
	nearCheck(t, seen, "fractional-utc", utc, time.Date(2023, 1, 1, 5, 0, 0, 500000000, time.UTC), 3*time.Hour, 3, nearPositioned)
	minus := nearRule(t, ROption{Freq: DAILY, Dtstart: time.Date(2020, 1, 1, 0, 0, 0, 0, time.FixedZone("minus120h", -120*3600)),
		Until: time.Date(2020, 2, 1, 0, 0, 0, 0, time.UTC)})
	nearCheck(t, seen, "fractional-minus120h", minus, time.Date(2020, 1, 20, 0, 0, 0, 500000000, time.UTC), nearDay, 3, nearPositioned)
}

// The hooks matter: each breaks the case it exists for. These are positive
// controls for the red runs, kept so a later change can't make a hook inert.
func TestNearHooksBreakTheirCases(t *testing.T) {
	saved := nearHooks
	t.Cleanup(func() { nearHooks = saved })

	nearHooks = saved
	nearHooks.fixedMargin = true
	loc := time.FixedZone("minus120h", -120*3600)
	r := nearRule(t, ROption{Freq: DAILY, Dtstart: time.Date(2020, 1, 1, 0, 0, 0, 0, loc),
		Until: time.Date(2020, 2, 1, 0, 0, 0, 0, time.UTC)})
	x := time.Date(2020, 1, 20, 0, 0, 0, 0, time.UTC)
	if r.Contains(x) {
		t.Errorf("with a fixed 3-day margin, Contains(%v) = true; the hook no longer breaks case 1", x)
	}

	if nearZoneBounds {
		nearHooks = saved
		nearHooks.zeroEndUnbounded = true
		zl := nearCustomZone(t, "ZeroEnd", []int32{0, -120 * 3600}, []int64{time.Time{}.Unix()}, []uint8{1})
		zr := nearRule(t, ROption{Freq: DAILY, Dtstart: time.Date(0, 1, 1, 0, 0, 0, 0, zl),
			Until: time.Date(1, 2, 1, 0, 0, 0, 0, time.UTC)})
		zx := time.Date(1, 1, 20, 0, 0, 0, 0, time.UTC)
		if zr.Contains(zx) {
			t.Errorf("reading a zero end as unbounded, Contains(%v) = true; the hook no longer breaks case 2", zx)
		}
	}
}
