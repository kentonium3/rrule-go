package rrule

import (
	"errors"
	"math"
	"testing"
	"time"
)

// Tests for AfterN, Count and Contains (kentonium3/rrule-go#42, #43, #44). Each method must give
// the answer of its composition over the existing iterator, which the helpers below compute.

func queryRule(t *testing.T, text string, lenient bool) *RRule {
	t.Helper()
	r, err := Parser{Lenient: lenient}.RRule(text)
	if err != nil {
		t.Fatalf("parse %q: %v", text, err)
	}
	return r
}

func querySet(t *testing.T, lines []string, loc *time.Location) *Set {
	t.Helper()
	set, err := Parser{}.RRuleSetFromLines(lines, loc)
	if err != nil {
		t.Fatalf("parse %q: %v", lines, err)
	}
	return set
}

func queryZone(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

// referenceAfterN is the composition AfterN must equal: the first value After(dt, inc) would
// return, and the iterator values after it, at most n.
func referenceAfterN(next Next, dt time.Time, n int, inc bool) []time.Time {
	result := []time.Time{}
	for len(result) < n {
		v, ok := next()
		if !ok {
			break
		}
		if len(result) == 0 && !(inc && !v.Before(dt) || !inc && v.After(dt)) {
			continue
		}
		result = append(result, v)
	}
	return result
}

// referenceContains is the composition Contains must equal: the first iterator value at or after
// dt exists and is dt. Unlike After(dt, true).Equal(dt), it does not read the zero time as "none".
func referenceContains(next Next, dt time.Time) bool {
	for {
		v, ok := next()
		if !ok {
			return false
		}
		if !v.Before(dt) {
			return v.Equal(dt)
		}
	}
}

func sameTimes(a, b []time.Time) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !a[i].Equal(b[i]) {
			return false
		}
	}
	return true
}

// within runs f and fails if it has not returned after limit.
func within(t *testing.T, limit time.Duration, what string, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		f()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(limit):
		t.Fatalf("%s did not return within %s", what, limit)
	}
}

// countingNext wraps next and counts its calls.
func countingNext(next Next, calls *int) Next {
	return func() (time.Time, bool) {
		*calls++
		return next()
	}
}

func TestQueryAfterNRule(t *testing.T) {
	r := queryRule(t, "DTSTART:20270104T090000Z\nRRULE:FREQ=DAILY;COUNT=10", false)
	all := r.All()
	cases := []struct {
		name string
		dt   time.Time
		n    int
		inc  bool
		want []time.Time
	}{
		{"exclusive at an occurrence", all[1], 3, false, all[2:5]},
		{"inclusive at an occurrence", all[1], 3, true, all[1:4]},
		{"between occurrences, exclusive", all[1].Add(time.Hour), 2, false, all[2:4]},
		{"between occurrences, inclusive", all[1].Add(time.Hour), 2, true, all[2:4]},
		{"before DTSTART", all[0].Add(-24 * time.Hour), 4, false, all[:4]},
		{"n zero", all[1], 0, true, []time.Time{}},
		{"n negative", all[1], -1, true, []time.Time{}},
		{"fewer remain", all[7], 5, true, all[7:]},
		{"after the end", all[9], 3, false, []time.Time{}},
		{"same instant in another location", all[1].In(queryZone(t, "Asia/Tokyo")), 3, true, all[1:4]},
	}
	for _, c := range cases {
		got := r.AfterN(c.dt, c.n, c.inc)
		if got == nil {
			t.Errorf("%s: nil result, want an empty non-nil slice at least", c.name)
		}
		if !sameTimes(got, c.want) {
			t.Errorf("%s: AfterN = %v, want %v", c.name, got, c.want)
		}
		if ref := referenceAfterN(r.Iterator(), c.dt, c.n, c.inc); !sameTimes(got, ref) {
			t.Errorf("%s: AfterN = %v, composition %v", c.name, got, ref)
		}
	}
}

func TestQueryAfterNLargeN(t *testing.T) {
	r := queryRule(t, "DTSTART:20270104T090000Z\nRRULE:FREQ=DAILY;COUNT=10", false)
	got := r.AfterN(time.Time{}, math.MaxInt32, false)
	if len(got) != 10 {
		t.Fatalf("len = %d, want 10", len(got))
	}
	// A large n must not be allocated up front (the lead, 2026-12-16).
	if cap(got) > 64 {
		t.Fatalf("cap = %d, want at most 64", cap(got))
	}
	set := querySet(t, []string{"RDATE:20270104T090000Z"}, time.UTC)
	if got := set.AfterN(time.Time{}, math.MaxInt32, false); len(got) != 1 || cap(got) > 64 {
		t.Fatalf("set: len %d cap %d", len(got), cap(got))
	}
}

func TestQueryAfterNSet(t *testing.T) {
	set := querySet(t, []string{
		"DTSTART;TZID=America/New_York:20270104T090000",
		"RRULE:FREQ=DAILY;COUNT=5",
		"RDATE;TZID=America/New_York:20270105T120000,20270107T090000",
		"EXDATE;TZID=America/New_York:20270106T090000",
	}, time.UTC)
	all := set.All()
	if len(all) != 5 { // 5 rule occurrences + 1 RDATE - 1 EXDATE; the other RDATE is a duplicate
		t.Fatalf("set.All() = %v", all)
	}
	if got := set.AfterN(all[0], 10, true); !sameTimes(got, all) {
		t.Fatalf("AfterN from DTSTART = %v, want %v", got, all)
	}
	rdate := time.Date(2027, 1, 5, 12, 0, 0, 0, queryZone(t, "America/New_York"))
	for _, inc := range []bool{false, true} {
		got := set.AfterN(rdate, 3, inc)
		if ref := referenceAfterN(set.Iterator(), rdate, 3, inc); !sameTimes(got, ref) {
			t.Fatalf("inc %v: AfterN = %v, composition %v", inc, got, ref)
		}
		if inc && !got[0].Equal(rdate) {
			t.Fatalf("inclusive AfterN from the RDATE starts at %v", got[0])
		}
	}
}

func TestQueryCountRule(t *testing.T) {
	start := time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)
	newRule := func(o ROption) *RRule {
		t.Helper()
		if o.Freq == 0 && o.Dtstart.IsZero() {
			o.Freq = DAILY
		}
		o.Dtstart = start
		r, err := NewRRule(o)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	bounded := map[string]*RRule{
		"NewRRule COUNT":           newRule(ROption{Freq: DAILY, Count: 7}),
		"NewRRule UNTIL":           newRule(ROption{Freq: DAILY, Until: start.AddDate(0, 0, 9)}),
		"NewRRule COUNT first":     newRule(ROption{Freq: DAILY, Count: 3, Until: start.AddDate(0, 0, 9)}),
		"NewRRule UNTIL first":     newRule(ROption{Freq: DAILY, Count: 30, Until: start.AddDate(0, 0, 9)}),
		"parsed COUNT":             queryRule(t, "DTSTART:20270104T090000Z\nRRULE:FREQ=DAILY;COUNT=7", false),
		"parsed UTC UNTIL":         queryRule(t, "DTSTART:20270104T090000Z\nRRULE:FREQ=DAILY;UNTIL=20270113T090000Z", false),
		"parsed floating UNTIL":    queryRule(t, "DTSTART:20270104T090000\nRRULE:FREQ=DAILY;UNTIL=20270113T090000", false),
		"parsed DATE UNTIL":        queryRule(t, "DTSTART;VALUE=DATE:20270104\nRRULE:FREQ=DAILY;UNTIL=20270113", false),
		"lenient COUNT and UNTIL":  queryRule(t, "DTSTART:20270104T090000Z\nRRULE:FREQ=DAILY;COUNT=4;UNTIL=20270113T090000Z", true),
		"zoned COUNT":              queryRule(t, "DTSTART;TZID=America/New_York:20270310T023000\nRRULE:FREQ=DAILY;COUNT=9", false),
		"empty rule with COUNT":    newRule(ROption{Freq: MINUTELY, Bysecond: []int{60}, Count: 3}),
		"empty rule with UNTIL":    newRule(ROption{Freq: MINUTELY, Bysecond: []int{60}, Until: start.AddDate(0, 0, 1)}),
		"HOURLY UNTIL across DST":  queryRule(t, "DTSTART;TZID=America/New_York:20271106T200000\nRRULE:FREQ=HOURLY;UNTIL=20271107T120000Z", false),
		"MONTHLY BYDAY with UNTIL": queryRule(t, "DTSTART:20270104T090000Z\nRRULE:FREQ=MONTHLY;BYDAY=-1FR;UNTIL=20281231T000000Z", false),
	}
	for name, r := range bounded {
		got, err := r.Count()
		if err != nil || got != len(r.All()) {
			t.Errorf("%s: Count = %d, %v; want %d, nil", name, got, err, len(r.All()))
		}
	}
	unbounded := map[string]*RRule{
		"NewRRule":           newRule(ROption{Freq: DAILY}),
		"NewRRule COUNT < 0": newRule(ROption{Freq: DAILY, Count: -2}),
		"parsed":             queryRule(t, "DTSTART:20270104T090000Z\nRRULE:FREQ=DAILY", false),
		"lenient COUNT=0":    queryRule(t, "DTSTART:20270104T090000Z\nRRULE:FREQ=DAILY;COUNT=0", true),
		"empty rule":         newRule(ROption{Freq: MINUTELY, Bysecond: []int{60}}),
	}
	for name, r := range unbounded {
		got, err := r.Count()
		if got != 0 || !errors.Is(err, ErrUnbounded) {
			t.Errorf("%s: Count = %d, %v; want 0, ErrUnbounded", name, got, err)
		}
	}
	if r := newRule(ROption{Freq: DAILY}); r.GetUntil().Nanosecond() == 0 {
		t.Fatalf("the default UNTIL %v has no sub-second fraction; bounded() relies on one", r.GetUntil())
	}
}

// TestQueryCountStopsAtCount: a COUNT-bounded rule with a distant UNTIL stops at COUNT without
// walking to UNTIL (the lead, 2026-12-16).
func TestQueryCountStopsAtCount(t *testing.T) {
	r := queryRule(t, "DTSTART:20270104T090000Z\nRRULE:FREQ=SECONDLY;COUNT=10;UNTIL=20670104T090000Z", true)
	within(t, 2*time.Second, "Count", func() {
		if got, err := r.Count(); got != 10 || err != nil {
			t.Errorf("Count = %d, %v; want 10, nil", got, err)
		}
	})
	calls := 0
	if got, err := countOccurrences(countingNext(r.Iterator(), &calls)); err != nil || got != 10 || calls != 11 {
		t.Fatalf("countOccurrences = %d after %d calls; want 10 after 11", got, calls)
	}
}

func TestQueryCountTransitions(t *testing.T) {
	start := time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)
	r, err := NewRRule(ROption{Freq: DAILY, Dtstart: start})
	if err != nil {
		t.Fatal(err)
	}
	set := &Set{}
	set.RRule(r)
	if _, err := set.Count(); !errors.Is(err, ErrUnbounded) {
		t.Fatalf("unbounded set: %v", err)
	}
	r.Until(start.AddDate(0, 0, 4))
	if got, err := r.Count(); got != 5 || err != nil {
		t.Fatalf("after Until: Count = %d, %v", got, err)
	}
	// The set holds the same pointer, so it sees the bound.
	if got, err := set.Count(); got != len(set.All()) || err != nil {
		t.Fatalf("set after Until: Count = %d, %v; All has %d", got, err, len(set.All()))
	}
	r.DTStart(start.AddDate(0, 0, 1))
	if got, err := r.Count(); got != 4 || err != nil {
		t.Fatalf("after DTStart: Count = %d, %v; want 4", got, err)
	}
	r.Until(time.Time{})
	if _, err := r.Count(); !errors.Is(err, ErrUnbounded) {
		t.Fatalf("after Until(zero): %v", err)
	}

	// Assigning OrigOptions without a rebuild changes nothing the iterator does, and so nothing
	// Count decides.
	unbounded, _ := NewRRule(ROption{Freq: SECONDLY, Dtstart: start})
	unbounded.OrigOptions.Count = 1
	unbounded.OrigOptions.Until = start.Add(time.Hour)
	if _, err := unbounded.Count(); !errors.Is(err, ErrUnbounded) {
		t.Fatalf("OrigOptions assigned: %v", err)
	}
	three, _ := NewRRule(ROption{Freq: DAILY, Dtstart: start, Count: 3})
	three.OrigOptions.Count = 0
	if got, err := three.Count(); got != 3 || err != nil {
		t.Fatalf("OrigOptions.Count cleared: Count = %d, %v; want 3", got, err)
	}
}

func TestQueryCountSet(t *testing.T) {
	if got, err := (&Set{}).Count(); got != 0 || err != nil {
		t.Fatalf("empty set: %d, %v", got, err)
	}
	cases := map[string][]string{
		"RDATE only, with a duplicate and an EXDATE": {
			"RDATE:20270104T090000Z,20270105T090000Z,20270105T090000Z,20270106T090000Z",
			"EXDATE:20270106T090000Z",
		},
		"bounded rule, RDATE on an occurrence": {
			"DTSTART:20270104T090000Z",
			"RRULE:FREQ=DAILY;COUNT=5",
			"RDATE:20270106T090000Z,20270110T090000Z",
		},
		"bounded rule, EXDATE and RDATE on one instant": {
			"DTSTART:20270104T090000Z",
			"RRULE:FREQ=DAILY;COUNT=5",
			"RDATE:20270110T090000Z",
			"EXDATE:20270110T090000Z,20270105T090000Z",
		},
	}
	for name, lines := range cases {
		set := querySet(t, lines, time.UTC)
		if got, err := set.Count(); got != len(set.All()) || err != nil {
			t.Errorf("%s: Count = %d, %v; All has %d", name, got, err, len(set.All()))
		}
	}
	unbounded := querySet(t, []string{"DTSTART:20270104T090000Z", "RRULE:FREQ=DAILY", "RDATE:20270104T100000Z"}, time.UTC)
	if got, err := unbounded.Count(); got != 0 || !errors.Is(err, ErrUnbounded) {
		t.Fatalf("unbounded set: %d, %v", got, err)
	}
}

func TestQueryContainsRule(t *testing.T) {
	ny := queryZone(t, "America/New_York")
	r := queryRule(t, "DTSTART;TZID=America/New_York:20270104T090000\nRRULE:FREQ=WEEKLY;BYDAY=MO,TH;COUNT=8", false)
	all := r.All()
	for _, occ := range all {
		for _, dt := range []time.Time{occ, occ.UTC(), occ.In(queryZone(t, "Asia/Tokyo"))} {
			if !r.Contains(dt) {
				t.Errorf("Contains(%v) = false", dt)
			}
		}
		for _, off := range []time.Duration{time.Second, -time.Second, 500 * time.Millisecond} {
			if r.Contains(occ.Add(off)) {
				t.Errorf("Contains(%v) = true", occ.Add(off))
			}
		}
	}
	for _, dt := range []time.Time{all[0].Add(-7 * 24 * time.Hour), all[len(all)-1].Add(7 * 24 * time.Hour), time.Time{}} {
		if r.Contains(dt) {
			t.Errorf("Contains(%v) = true", dt)
		}
	}

	// DST gap: 02:30 does not exist on 2027-03-14 in New York; the occurrence is the shifted
	// instant iteration yields (RFC 5545 section 3.3.5).
	gap := queryRule(t, "DTSTART;TZID=America/New_York:20270312T023000\nRRULE:FREQ=DAILY;COUNT=4", false)
	shifted := gap.All()[2]
	if shifted.Day() != 14 || !gap.Contains(shifted) {
		t.Fatalf("gap occurrence %v not contained", shifted)
	}
	if gap.Contains(time.Date(2027, 3, 14, 1, 30, 0, 0, ny)) {
		t.Fatal("the hour before the gap is contained")
	}

	// DST fold: the iterator walks wall-clock hours, so 01:30 on 2027-11-07 occurs once, as its
	// first (EDT) instant (RFC 5545 section 3.3.5). The second 01:30 (EST) is not an occurrence.
	// Contains follows All for both.
	fold := queryRule(t, "DTSTART;TZID=America/New_York:20271107T000000\nRRULE:FREQ=HOURLY;BYMINUTE=30;COUNT=4", false)
	first := time.Date(2027, 11, 7, 5, 30, 0, 0, time.UTC)  // 01:30 EDT
	second := time.Date(2027, 11, 7, 6, 30, 0, 0, time.UTC) // 01:30 EST
	inAll := map[bool]bool{}
	for _, occ := range fold.All() {
		if !fold.Contains(occ) {
			t.Errorf("fold occurrence %v not contained", occ)
		}
		if occ.Equal(first) {
			inAll[true] = true
		}
		if occ.Equal(second) {
			inAll[false] = true
		}
	}
	if fold.Contains(first) != inAll[true] || fold.Contains(second) != inAll[false] || !inAll[true] {
		t.Fatalf("fold: Contains(EDT) %v, Contains(EST) %v; All %v", fold.Contains(first), fold.Contains(second), fold.All())
	}
}

func TestQueryContainsSet(t *testing.T) {
	// The zero time: After uses it to mean "none", so After(t, true).Equal(t) is true for an
	// empty set. Contains must not be.
	empty := &Set{}
	if !empty.After(time.Time{}, true).Equal(time.Time{}) {
		t.Fatal("the composition's zero-time pitfall is gone; revisit this test")
	}
	if empty.Contains(time.Time{}) {
		t.Fatal("empty set contains the zero time")
	}
	zero := &Set{}
	zero.RDate(time.Time{})
	if !zero.Contains(time.Time{}) {
		t.Fatal("a set whose RDATE is the zero time does not contain it")
	}

	set := querySet(t, []string{
		"DTSTART:20270104T090000Z",
		"RRULE:FREQ=DAILY;COUNT=5",
		"RDATE:20270105T090000Z,20270110T090000Z",
		"EXDATE:20270110T090000Z",
	}, time.UTC)
	// RDATE and EXDATE on one instant: EXDATE wins.
	if set.Contains(time.Date(2027, 1, 10, 9, 0, 0, 0, time.UTC)) {
		t.Fatal("an instant that is both RDATE and EXDATE is contained")
	}
	// An RRULE occurrence that is also an RDATE: contained, and counted once.
	if !set.Contains(time.Date(2027, 1, 5, 9, 0, 0, 0, time.UTC)) {
		t.Fatal("an RRULE occurrence that is also an RDATE is not contained")
	}
	if got, _ := set.Count(); got != 5 {
		t.Fatalf("Count = %d, want 5", got)
	}
}

// TestQueryContainsDateExdate: a DATE EXDATE matches each occurrence by its date in the location
// it is given in (Set.Iterator, v1.12.0). The query methods inherit exactly that
// (the lead, 2026-12-16): the same instant written as an RDATE on another date survives, as All
// returns it.
func TestQueryContainsDateExdate(t *testing.T) {
	set := querySet(t, []string{
		"DTSTART;TZID=America/New_York:20270104T230000",
		"RRULE:FREQ=DAILY;COUNT=4",
		"EXDATE;VALUE=DATE:20270105",
		"RDATE:20270106T040000Z",
	}, time.UTC)
	ny := queryZone(t, "America/New_York")
	removed := time.Date(2027, 1, 5, 23, 0, 0, 0, ny) // 2027-01-06T04:00Z, also the RDATE
	other := time.Date(2027, 1, 6, 23, 0, 0, 0, ny)
	all := set.All()
	inAll := func(dt time.Time) bool {
		for _, v := range all {
			if v.Equal(dt) {
				return true
			}
		}
		return false
	}
	for _, dt := range []time.Time{removed, other, removed.Add(time.Hour)} {
		if got := set.Contains(dt); got != inAll(dt) {
			t.Errorf("Contains(%v) = %v, All has it: %v", dt, got, inAll(dt))
		}
	}
	if !set.Contains(removed) {
		t.Error("the RDATE written on 2027-01-06 UTC should survive the DATE EXDATE of 2027-01-05")
	}
	if got, _ := set.Count(); got != len(all) {
		t.Errorf("Count = %d, All has %d", got, len(all))
	}

	// Without the RDATE, the rule occurrence on the EXDATE's date is removed.
	plain := querySet(t, []string{
		"DTSTART;TZID=America/New_York:20270104T230000",
		"RRULE:FREQ=DAILY;COUNT=4",
		"EXDATE;VALUE=DATE:20270105",
	}, time.UTC)
	if plain.Contains(removed) {
		t.Error("the rule occurrence on the DATE EXDATE's date is contained")
	}
}

// TestQueryOneWalk counts iterator steps: each helper reads only the values it needs.
func TestQueryOneWalk(t *testing.T) {
	r := queryRule(t, "DTSTART:20270104T090000Z\nRRULE:FREQ=DAILY;COUNT=10", false)
	all := r.All()
	calls := 0
	if got := afterN(countingNext(r.Iterator(), &calls), all[3], 3, false); !sameTimes(got, all[4:7]) || calls != 7 {
		t.Fatalf("afterN = %v after %d calls; want %v after 7", got, calls, all[4:7])
	}
	calls = 0
	if !isOccurrence(countingNext(r.Iterator(), &calls), all[3]) || calls != 4 {
		t.Fatalf("isOccurrence(4th) after %d calls, want 4", calls)
	}
	calls = 0
	if isOccurrence(countingNext(r.Iterator(), &calls), all[3].Add(time.Hour)) || calls != 5 {
		t.Fatalf("isOccurrence(between 4th and 5th) after %d calls, want 5", calls)
	}
}

// TestQueryRefusesBeforeIterating: building a Set iterator pulls the rule's first occurrence, so
// AfterN with n <= 0 and Count on an unbounded schedule must return before building one. A
// SECONDLY rule with BYSETPOS=2 never matches (each one-second period has one instance) and has
// no UNTIL, so finding its first occurrence scans for minutes; the limit is generous so a loaded
// machine is unlikely to fail correct code. Only the Set calls can show the construction order,
// since building an RRule iterator is cheap; the RRule calls check a prompt return.
func TestQueryRefusesBeforeIterating(t *testing.T) {
	r, err := NewRRule(ROption{Freq: SECONDLY, Dtstart: time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC), Bysetpos: []int{2}})
	if err != nil {
		t.Fatal(err)
	}
	set := &Set{}
	set.RRule(r)
	within(t, 2*time.Second, "RRule.Count", func() {
		if _, err := r.Count(); !errors.Is(err, ErrUnbounded) {
			t.Errorf("RRule.Count: %v", err)
		}
	})
	within(t, 2*time.Second, "Set.Count", func() {
		if _, err := set.Count(); !errors.Is(err, ErrUnbounded) {
			t.Errorf("Set.Count: %v", err)
		}
	})
	within(t, 2*time.Second, "RRule.AfterN(0)", func() { r.AfterN(time.Time{}, 0, false) })
	within(t, 2*time.Second, "Set.AfterN(0)", func() { set.AfterN(time.Time{}, 0, false) })
}
