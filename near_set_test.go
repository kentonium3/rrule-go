package rrule

import (
	"testing"
	"time"
)

// Deterministic regressions for positioned Set queries (kentonium3/rrule-go#41).
//
// Each case compares Set.Between, After, AfterN and Contains with the same
// helpers run over set.Iterator(), the full walk from DTSTART: by instant,
// Location() pointer, zone name and offset. Cases also state whether the
// set's rule iterator must be positioned or must fall back, which
// nearHooks.observe reports. A set positions its rule only when the rule is
// eligible at x and condition S1 holds: no RDATE at or after x has a
// Location() other than the rule's (see docs/design.md).

// nearSetCheck runs the four Set queries at x against the full walk. Between
// spans [x, x+span]; AfterN asks for n values. want is checked for every
// query; a set without an RRULE must build no rule iterator at all. Only UTC
// rules are positioned before Go 1.19.
func nearSetCheck(t *testing.T, seen *[]bool, name string, set *Set, x time.Time, span time.Duration, n int, want nearWant) {
	t.Helper()
	if want == nearPositioned && !nearZoneBounds && set.rrule.dtstart.Location() != time.UTC {
		want = nearFallback
	}
	expect := func(query string) {
		t.Helper()
		got := *seen
		*seen = nil
		if set.rrule == nil {
			if len(got) != 0 {
				t.Errorf("%s: %s built %d rule iterators for a set without an RRULE", name, query, len(got))
			}
			return
		}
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
	if got, ref := set.Contains(x), isOccurrence(set.Iterator(), x); got != ref {
		t.Errorf("%s: Contains(%v) = %v, full walk %v", name, x, got, ref)
	}
	expect("Contains")
	for _, inc := range []bool{true, false} {
		if got, ref := set.After(x, inc), after(set.Iterator(), x, inc); !nearSame(got, ref) {
			t.Errorf("%s: After(%v, %v) = %v, full walk %v", name, x, inc, got, ref)
		}
		expect("After")
		if got, ref := set.AfterN(x, n, inc), afterN(set.Iterator(), x, n, inc); !nearSameList(got, ref) {
			t.Errorf("%s: AfterN(%v, %d, %v) = %v, full walk %v", name, x, n, inc, got, ref)
		}
		expect("AfterN")
		b := x.Add(span)
		if got, ref := set.Between(x, b, inc), between(set.Iterator(), x, b, inc); !nearSameList(got, ref) {
			t.Errorf("%s: Between(%v, %v, %v) = %v, full walk %v", name, x, b, inc, got, ref)
		}
		expect("Between")
	}
}

func nearSet(t *testing.T, r *RRule, rdates ...time.Time) *Set {
	t.Helper()
	set := &Set{}
	if r != nil {
		set.RRule(r)
	}
	for _, d := range rdates {
		set.RDate(d)
	}
	return set
}

func nearParseSet(t *testing.T, text string) *Set {
	t.Helper()
	set, err := StrToRRuleSet(text)
	if err != nil {
		t.Fatalf("parse %q: %v", text, err)
	}
	return set
}

// Case 1: an RDATE ties with a rule occurrence in another location. The merge
// returns whichever source it took a value from last, which depends on
// history before x, so the full walk returns the rule's 09:00 EDT here. A
// positioned rule without the S1 scan returns 13:00 UTC.
func TestNearSetTieAcrossLocations(t *testing.T) {
	seen := nearInstall(t)
	ny := nearLoad(t, "America/New_York")
	r := nearRule(t, ROption{Freq: MONTHLY, Bymonthday: []int{15},
		Dtstart: time.Date(2020, 1, 15, 9, 0, 0, 0, ny)})
	tie := time.Date(2026, 6, 15, 13, 0, 0, 0, time.UTC)
	set := nearSet(t, r, tie)
	x := time.Date(2026, 6, 14, 0, 0, 0, 0, time.UTC)

	got := set.After(x, true)
	if want := time.Date(2026, 6, 15, 9, 0, 0, 0, ny); !nearSame(got, want) || got.Location() != ny {
		t.Errorf("After(x, true) = %v (%p), want the rule's %v (%p)", got, got.Location(), want, ny)
	}
	*seen = nil
	nearSetCheck(t, seen, "tie", set, x, 60*nearDay, 4, nearFallback)
	// One second after the tie no RDATE is at or after x, so S1 holds.
	nearSetCheck(t, seen, "after tie", set, tie.Add(time.Second), 60*nearDay, 4, nearPositioned)
	// The tie RDATE at exactly x still counts.
	nearSetCheck(t, seen, "tie at x", set, tie, 60*nearDay, 4, nearFallback)
}

// Case 2: the parser usually loads each TZID separately, so a future
// RDATE;TZID=America/New_York in a New York set has another *Location and the
// set falls back. TestNearSetResolverSharedLocation covers the exception.
func TestNearSetParsedTZIDRDate(t *testing.T) {
	seen := nearInstall(t)
	nearLoad(t, "America/New_York")
	set := nearParseSet(t, "DTSTART;TZID=America/New_York:20200101T090000\n"+
		"RRULE:FREQ=DAILY\n"+
		"RDATE;TZID=America/New_York:20260620T090000,20260621T120000")
	if set.rdate[0].Location() == set.rrule.dtstart.Location() {
		t.Fatalf("parsed RDATE shares the rule's *Location; the case no longer tests S1")
	}
	x := time.Date(2026, 6, 14, 0, 0, 0, 0, time.UTC)
	nearSetCheck(t, seen, "parsed TZID RDATE", set, x, 30*nearDay, 10, nearFallback)
	// After the last RDATE the rule is positioned.
	nearSetCheck(t, seen, "past RDATEs", set, time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC),
		30*nearDay, 10, nearPositioned)
}

// Case 2b: a Parser.Resolver that returns one shared *time.Location for the
// TZIDs of DTSTART and the RDATEs keeps the fast path: S1 holds by pointer.
func TestNearSetResolverSharedLocation(t *testing.T) {
	seen := nearInstall(t)
	ny := nearLoad(t, "America/New_York")
	p := Parser{Resolver: TZIDResolverFunc(func(name string) (*time.Location, error) {
		return ny, nil
	})}
	set, err := p.RRuleSet("DTSTART;TZID=Office/Main:20200101T090000\n" +
		"RRULE:FREQ=DAILY\n" +
		"RDATE;TZID=Office/Main:20260620T120000,20260621T090000\n" +
		"RDATE;TZID=Office/Branch:20260622T120000")
	if err != nil {
		t.Fatal(err)
	}
	if set.rrule.dtstart.Location() != ny {
		t.Fatalf("DTSTART location %p, want the resolver's %p", set.rrule.dtstart.Location(), ny)
	}
	for i, d := range set.rdate {
		if d.Location() != ny {
			t.Fatalf("RDATE %d location %p, want the resolver's %p", i, d.Location(), ny)
		}
	}
	x := time.Date(2026, 6, 14, 0, 0, 0, 0, time.UTC)
	nearSetCheck(t, seen, "resolver shared location", set, x, 30*nearDay, 10, nearPositioned)
}

// Case 3: Codex's sparse rule, which never matches (February 30), with eight
// RDATEs in 2002 in another location. The set falls back to the full walk,
// which scans to UNTIL as v1.13.0 does; TestNearSetSparseFallbackCost reports
// the time.
func nearSparseSet(t testing.TB) (*Set, time.Time) {
	r, err := NewRRule(ROption{Freq: DAILY, Bymonth: []int{2}, Bymonthday: []int{30},
		Dtstart: time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC),
		Until:   time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}
	other := time.FixedZone("plus3", 3*3600)
	set := &Set{}
	set.RRule(r)
	for m := 1; m <= 8; m++ {
		set.RDate(time.Date(2002, time.Month(m), 10, 12, 0, 0, 0, other))
	}
	return set, time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
}

func TestNearSetSparseFallback(t *testing.T) {
	if testing.Short() {
		t.Skip("each query scans the rule to year 9999")
	}
	seen := nearInstall(t)
	set, x := nearSparseSet(t)
	nearSetCheck(t, seen, "sparse", set, x, 400*nearDay, 3, nearFallback)
}

// BenchmarkNearSetSparseFallback times one fallback query on the sparse set,
// for comparison with v1.13.0's Set.After on the same set (at most 10%
// slower).
func BenchmarkNearSetSparseFallback(b *testing.B) {
	set, x := nearSparseSet(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		set.After(x, false)
	}
}

// Case 4: a DATE EXDATE on a day where an RDATE in the rule's location ties
// with a rule occurrence. Both values are removed, whichever the merge keeps.
func TestNearSetDateExdateTie(t *testing.T) {
	seen := nearInstall(t)
	set := nearParseSet(t, "DTSTART:20200101T090000Z\n"+
		"RRULE:FREQ=DAILY\n"+
		"RDATE:20260615T090000Z,20260616T090000Z,20260616T100000Z\n"+
		"EXDATE;VALUE=DATE:20260615,20260617")
	if set.rdate[0].Location() != time.UTC {
		t.Fatalf("parsed UTC RDATE is in %v, want time.UTC", set.rdate[0].Location())
	}
	for _, x := range []time.Time{
		time.Date(2026, 6, 10, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 6, 15, 9, 0, 0, 0, time.UTC),
		time.Date(2026, 6, 16, 9, 0, 0, 0, time.UTC),
	} {
		nearSetCheck(t, seen, "DATE EXDATE tie "+x.Format(time.RFC3339), set, x, 10*nearDay, 6, nearPositioned)
	}
	if set.Contains(time.Date(2026, 6, 15, 9, 0, 0, 0, time.UTC)) {
		t.Errorf("Contains(2026-06-15T09:00Z) = true, want the DATE EXDATE to remove it")
	}

	// The same with a zoned rule and an RDATE sharing its *Location.
	nearLoad(t, "America/New_York")
	zoned := nearParseSet(t, "DTSTART;TZID=America/New_York:20200101T090000\n"+
		"RRULE:FREQ=DAILY\n"+
		"EXDATE;VALUE=DATE:20260615")
	ny := zoned.rrule.dtstart.Location()
	zoned.RDate(time.Date(2026, 6, 15, 9, 0, 0, 0, ny))
	if zoned.Contains(time.Date(2026, 6, 15, 9, 0, 0, 0, ny)) {
		t.Errorf("zoned Contains(2026-06-15 09:00 EDT) = true, want the DATE EXDATE to remove it")
	}
	nearSetCheck(t, seen, "zoned DATE EXDATE tie", zoned, time.Date(2026, 6, 10, 0, 0, 0, 0, time.UTC),
		10*nearDay, 6, nearPositioned)
}

// Case 5: history before x. An RDATE before x equal to a rule occurrence, and
// an RDATE before x in another location, don't affect values at or after x,
// so the set is positioned.
func TestNearSetPreXHistory(t *testing.T) {
	seen := nearInstall(t)
	ny := nearLoad(t, "America/New_York")
	r := nearRule(t, ROption{Freq: DAILY, Byhour: []int{9, 18},
		Dtstart: time.Date(2020, 1, 1, 9, 0, 0, 0, time.UTC)})
	set := nearSet(t, r,
		time.Date(2026, 6, 13, 9, 0, 0, 0, time.UTC),  // ties with the rule, before x
		time.Date(2026, 6, 13, 14, 0, 0, 0, time.UTC), // an extra value before x
		time.Date(2026, 6, 13, 14, 0, 0, 0, ny),       // 18:00Z, ties in another location, before x
		time.Date(2026, 6, 20, 12, 0, 0, 0, time.UTC), // after x, rule's location
	)
	for _, x := range []time.Time{
		time.Date(2026, 6, 14, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 6, 13, 18, 0, 1, 0, time.UTC), // one second after the cross-location tie
	} {
		nearSetCheck(t, seen, "pre-x history "+x.Format(time.RFC3339), set, x, 10*nearDay, 6, nearPositioned)
	}
	// At the cross-location tie itself, S1 fails.
	nearSetCheck(t, seen, "at cross-location tie", set, time.Date(2026, 6, 13, 18, 0, 0, 0, time.UTC),
		10*nearDay, 6, nearFallback)
}

// Case 6: EXDATEs before x and at x.
func TestNearSetExdate(t *testing.T) {
	seen := nearInstall(t)
	r := nearRule(t, ROption{Freq: DAILY, Dtstart: time.Date(2020, 1, 1, 9, 0, 0, 0, time.UTC)})
	set := nearSet(t, r, time.Date(2026, 6, 14, 9, 0, 0, 0, time.UTC))
	x := time.Date(2026, 6, 14, 9, 0, 0, 0, time.UTC)
	set.ExDate(time.Date(2026, 6, 12, 9, 0, 0, 0, time.UTC)) // before x
	set.ExDate(x)                                            // at x, also an RDATE
	set.ExDate(time.Date(2026, 6, 16, 9, 0, 0, 0, time.UTC)) // after x
	nearSetCheck(t, seen, "EXDATE at x", set, x, 10*nearDay, 6, nearPositioned)
	nearSetCheck(t, seen, "EXDATE before x", set, x.Add(-36*time.Hour), 10*nearDay, 6, nearPositioned)
	if set.Contains(x) {
		t.Errorf("Contains(%v) = true, want the EXDATE to remove it", x)
	}
}

// Case 7: PERIOD RDATEs parsed from text after x, in the rule's location (a
// UTC set) and in another one.
func TestNearSetPeriodRDates(t *testing.T) {
	seen := nearInstall(t)
	set := nearParseSet(t, "DTSTART:20200101T090000Z\n"+
		"RRULE:FREQ=DAILY;BYHOUR=9\n"+
		"RDATE;VALUE=PERIOD:20260615T090000Z/PT1H,20260616T120000Z/20260616T130000Z")
	x := time.Date(2026, 6, 14, 0, 0, 0, 0, time.UTC)
	nearSetCheck(t, seen, "UTC PERIOD", set, x, 10*nearDay, 6, nearPositioned)

	nearLoad(t, "Europe/Paris")
	other := nearParseSet(t, "DTSTART:20200101T090000Z\n"+
		"RRULE:FREQ=DAILY;BYHOUR=9\n"+
		"RDATE;VALUE=PERIOD;TZID=Europe/Paris:20260615T110000/PT1H")
	nearSetCheck(t, seen, "Paris PERIOD", other, x, 10*nearDay, 6, nearFallback)
	nearSetCheck(t, seen, "past Paris PERIOD", other, time.Date(2026, 6, 16, 0, 0, 0, 0, time.UTC),
		10*nearDay, 6, nearPositioned)
}

// Case 8: a UTC rule with UTC RDATEs after x is positioned.
func TestNearSetPositioned(t *testing.T) {
	seen := nearInstall(t)
	r := nearRule(t, ROption{Freq: DAILY, Dtstart: time.Date(2006, 1, 1, 8, 0, 0, 0, time.UTC)})
	set := nearSet(t, r,
		time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC),
		time.Date(2026, 6, 20, 8, 0, 0, 0, time.UTC), // ties with the rule
		time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC),
	)
	set.ExDate(time.Date(2026, 6, 18, 8, 0, 0, 0, time.UTC))
	nearSetCheck(t, seen, "positioned", set, time.Date(2026, 6, 14, 0, 0, 0, 0, time.UTC), 31*nearDay, 8, nearPositioned)

	// The rule's own non-UTC location shares its pointer with code-built
	// RDATEs, so those don't block positioning.
	ny := nearLoad(t, "America/New_York")
	rny := nearRule(t, ROption{Freq: DAILY, Dtstart: time.Date(2006, 1, 1, 8, 0, 0, 0, ny)})
	nyset := nearSet(t, rny, time.Date(2026, 6, 15, 12, 0, 0, 0, ny), time.Date(2026, 6, 20, 8, 0, 0, 0, ny))
	nearSetCheck(t, seen, "positioned NY", nyset, time.Date(2026, 6, 14, 0, 0, 0, 0, time.UTC), 31*nearDay, 8, nearPositioned)

	// Ineligible rules fall back: COUNT, and a query at or before DTSTART.
	rc := nearRule(t, ROption{Freq: DAILY, Count: 10000, Dtstart: time.Date(2006, 1, 1, 8, 0, 0, 0, time.UTC)})
	nearSetCheck(t, seen, "COUNT", nearSet(t, rc, time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)),
		time.Date(2026, 6, 14, 0, 0, 0, 0, time.UTC), 31*nearDay, 8, nearFallback)
	nearSetCheck(t, seen, "before DTSTART", set, time.Date(2005, 6, 14, 0, 0, 0, 0, time.UTC), 31*nearDay, 8, nearFallback)

	// A set without an RRULE builds no rule iterator.
	nearSetCheck(t, seen, "no RRULE", nearSet(t, nil, time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC),
		time.Date(2026, 6, 16, 12, 0, 0, 0, time.UTC)), time.Date(2026, 6, 14, 0, 0, 0, 0, time.UTC), 31*nearDay, 8, nearAny)
}

// Case 9: a fractional-second x, in both inc modes (nearSetCheck runs both),
// for all four Set methods. Values are whole seconds, so x is never one.
func TestNearSetFractionalX(t *testing.T) {
	seen := nearInstall(t)
	r := nearRule(t, ROption{Freq: HOURLY, Dtstart: time.Date(2006, 1, 1, 8, 0, 0, 0, time.UTC)})
	set := nearSet(t, r, time.Date(2026, 6, 14, 10, 0, 0, 0, time.UTC), time.Date(2026, 6, 14, 10, 30, 0, 0, time.UTC))
	for _, x := range []time.Time{
		time.Date(2026, 6, 14, 9, 59, 59, 500000000, time.UTC),
		time.Date(2026, 6, 14, 10, 0, 0, 1, time.UTC),
		time.Date(2026, 6, 14, 10, 29, 59, 999999999, time.UTC),
	} {
		nearSetCheck(t, seen, "fractional "+x.Format(time.RFC3339Nano), set, x, 3*time.Hour, 4, nearPositioned)
	}
}
