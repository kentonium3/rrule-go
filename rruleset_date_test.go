package rrule

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// Tests for DATE values in sets and resolver-backed RDATE/EXDATE output.

var dateModes = []Parser{{}, {Lenient: true}}

func dateOcc(s *Set, n int) string {
	var out []string
	next := s.Iterator()
	for i := 0; i < n; i++ {
		v, ok := next()
		if !ok {
			break
		}
		out = append(out, v.Format(time.RFC3339))
	}
	return strings.Join(out, ",")
}

// checkDateSet parses text, compares the printed lines and the occurrences,
// then checks that the printed text parses back to the same set.
func checkDateSet(t *testing.T, p Parser, text, wantText, wantOcc string) {
	t.Helper()
	s, err := p.RRuleSet(text)
	if err != nil {
		t.Errorf("lenient=%v RRuleSet(%q): %v", p.Lenient, text, err)
		return
	}
	got := s.String()
	if wantText != "" && got != wantText {
		t.Errorf("lenient=%v String(%q):\n got %q\nwant %q", p.Lenient, text, got, wantText)
	}
	occ := dateOcc(s, 40)
	if wantOcc != "" && occ != wantOcc {
		t.Errorf("lenient=%v occurrences(%q):\n got %s\nwant %s", p.Lenient, text, occ, wantOcc)
	}
	again, err := p.RRuleSet(got)
	if err != nil {
		t.Errorf("lenient=%v reparse(%q): %v", p.Lenient, got, err)
		return
	}
	if again.String() != got || dateOcc(again, 40) != occ {
		t.Errorf("lenient=%v round trip of %q:\n got %q, %s\nwant %q, %s", p.Lenient, text, again.String(), dateOcc(again, 40), got, occ)
	}
}

func TestDateStory3(t *testing.T) {
	for _, p := range dateModes {
		checkDateSet(t, p,
			"DTSTART;VALUE=DATE:20260101\nRRULE:FREQ=DAILY;COUNT=3\nEXDATE;VALUE=DATE:20260102",
			"DTSTART;VALUE=DATE:20260101\nRRULE:FREQ=DAILY;COUNT=3\nEXDATE;VALUE=DATE:20260102",
			"2026-01-01T00:00:00Z,2026-01-03T00:00:00Z")
		checkDateSet(t, p,
			"DTSTART;VALUE=DATE:20260101\nRRULE:FREQ=DAILY;COUNT=2\nRDATE;VALUE=DATE:20260110",
			"DTSTART;VALUE=DATE:20260101\nRRULE:FREQ=DAILY;COUNT=2\nRDATE;VALUE=DATE:20260110",
			"2026-01-01T00:00:00Z,2026-01-02T00:00:00Z,2026-01-10T00:00:00Z")
	}
}

func TestDateOutputTable(t *testing.T) {
	for _, p := range dateModes {
		// Mixed lists: each value keeps its own form.
		checkDateSet(t, p,
			"DTSTART:20260101T090000Z\nRDATE:20260105,20260106T090000Z",
			"DTSTART:20260101T090000Z\nRDATE;VALUE=DATE:20260105\nRDATE:20260106T090000Z", "")
		checkDateSet(t, p,
			"DTSTART:20260101T090000Z\nRDATE;VALUE=DATE:20260105,20260106T090000Z",
			"DTSTART:20260101T090000Z\nRDATE;VALUE=DATE:20260105\nRDATE:20260106T090000Z", "")
		// The Denver set: a DATE value with no TZID prints as DATE; one with
		// a TZID prints as today, midnight in that zone.
		checkDateSet(t, p,
			"DTSTART;TZID=America/Denver:20180101T090000\nRDATE:20180223\nRDATE;VALUE=DATE;TZID=America/Denver:20180224",
			"DTSTART;TZID=America/Denver:20180101T090000\nRDATE;VALUE=DATE:20180223\nRDATE;TZID=America/Denver:20180224T000000",
			// With no RRULE, DTSTART is not an occurrence, as before.
			"2018-02-23T00:00:00-07:00,2018-02-24T00:00:00-07:00")
		// Controls that print as today.
		checkDateSet(t, p,
			"DTSTART:20260101T090000Z\nRDATE;TZID=UTC:20260105T090000\nEXDATE:20260106T090000\nRDATE:20260107T090000",
			"DTSTART:20260101T090000Z\nRDATE:20260105T090000Z\nRDATE:20260107T090000Z\nEXDATE:20260106T090000Z", "")
	}
	// The existing TestRDateValueDateStr cases.
	s, err := StrSliceToRRuleSet([]string{"RDATE;VALUE=DATE;TZID=America/Denver:20180223"})
	if err != nil {
		t.Fatal(err)
	}
	if got := s.String(); got != "RDATE;TZID=America/Denver:20180223T000000" {
		t.Errorf("TZID DATE: %q", got)
	}
	s, err = StrSliceToRRuleSet([]string{"RDATE;VALUE=DATE:20180223"})
	if err != nil {
		t.Fatal(err)
	}
	if got := s.String(); got != "RDATE;VALUE=DATE:20180223" {
		t.Errorf("DATE: %q", got)
	}
}

func TestDatePublicSetters(t *testing.T) {
	d := time.Date(2026, 1, 20, 0, 0, 0, 0, time.UTC)
	s, err := StrToRRuleSet("DTSTART:20260101T090000Z\nRDATE;VALUE=DATE:20260105\nEXDATE;VALUE=DATE:20260106")
	if err != nil {
		t.Fatal(err)
	}
	s.RDate(d)
	s.ExDate(d.AddDate(0, 0, 1))
	want := "DTSTART:20260101T090000Z\nRDATE;VALUE=DATE:20260105\nRDATE:20260120T000000Z\nEXDATE;VALUE=DATE:20260106\nEXDATE:20260121T000000Z"
	if got := s.String(); got != want {
		t.Errorf("after setters:\n got %q\nwant %q", got, want)
	}
	// A changed element of the returned slice falls back to legacy output.
	s.GetRDate()[0] = time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC).Add(time.Hour)
	if got := s.String(); !strings.Contains(got, "RDATE:20260105T010000Z\n") {
		t.Errorf("modified slice: %q", got)
	}
	s.SetRDates([]time.Time{d})
	s.SetExDates([]time.Time{d})
	if got := s.String(); got != "DTSTART:20260101T090000Z\nRDATE:20260120T000000Z\nEXDATE:20260120T000000Z" {
		t.Errorf("after Set*Dates: %q", got)
	}
	// Code-built sets print as today.
	var c Set
	c.RDate(d)
	c.ExDate(d)
	if got := c.String(); got != "RDATE:20260120T000000Z\nEXDATE:20260120T000000Z" {
		t.Errorf("code-built: %q", got)
	}
}

func TestDateResolverValues(t *testing.T) {
	for _, p := range mapParsers {
		checkDateSet(t, p,
			"DTSTART;TZID=Eastern Standard Time:20260101T090000\nRRULE:FREQ=DAILY;COUNT=3\nRDATE;VALUE=DATE;TZID=Eastern Standard Time:20260110\nEXDATE;TZID=Eastern Standard Time:20260102T090000\nRDATE;TZID=\"x,y\":20260111T090000",
			"DTSTART;TZID=Eastern Standard Time:20260101T090000\nRRULE:FREQ=DAILY;COUNT=3\nRDATE;TZID=Eastern Standard Time:20260110T000000\nRDATE;TZID=\"x,y\":20260111T090000\nEXDATE;TZID=Eastern Standard Time:20260102T090000",
			"2026-01-01T09:00:00-05:00,2026-01-03T09:00:00-05:00,2026-01-10T00:00:00-05:00,2026-01-11T09:00:00+09:00")
	}
}

// TestDateExdateMatchesCivilDate: a DATE EXDATE excludes every
// occurrence on its civil date, in the occurrence's own location.
func TestDateExdateMatchesCivilDate(t *testing.T) {
	for _, p := range dateModes {
		checkDateSet(t, p,
			"DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=3\nEXDATE;VALUE=DATE:20260102",
			"DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=3\nEXDATE;VALUE=DATE:20260102",
			"2026-01-01T09:00:00Z,2026-01-03T09:00:00Z")
		// 20:00 in New York is the next day in UTC: the civil date in the
		// occurrence's own zone decides.
		checkDateSet(t, p,
			"DTSTART;TZID=America/New_York:20260101T200000\nRRULE:FREQ=DAILY;COUNT=3\nEXDATE;VALUE=DATE:20260102",
			"DTSTART;TZID=America/New_York:20260101T200000\nRRULE:FREQ=DAILY;COUNT=3\nEXDATE;VALUE=DATE:20260102",
			"2026-01-01T20:00:00-05:00,2026-01-03T20:00:00-05:00")
		// HOURLY loses every occurrence on that date; an RDATE on it too.
		checkDateSet(t, p,
			"DTSTART:20260101T220000Z\nRRULE:FREQ=HOURLY;COUNT=30\nRDATE:20260102T153000Z\nEXDATE;VALUE=DATE:20260102",
			"",
			"2026-01-01T22:00:00Z,2026-01-01T23:00:00Z,2026-01-03T00:00:00Z,2026-01-03T01:00:00Z,2026-01-03T02:00:00Z,2026-01-03T03:00:00Z")
		// A DATE EXDATE with a TZID still matches only midnight in that zone.
		checkDateSet(t, p,
			"DTSTART;TZID=America/New_York:20260101T090000\nRRULE:FREQ=DAILY;COUNT=3\nEXDATE;VALUE=DATE;TZID=America/New_York:20260102",
			"",
			"2026-01-01T09:00:00-05:00,2026-01-02T09:00:00-05:00,2026-01-03T09:00:00-05:00")
		checkDateSet(t, p,
			"DTSTART;TZID=America/New_York:20260101T000000\nRRULE:FREQ=DAILY;COUNT=3\nEXDATE;VALUE=DATE;TZID=America/New_York:20260102",
			"",
			"2026-01-01T00:00:00-05:00,2026-01-03T00:00:00-05:00")
		// Timed EXDATEs still match exact instants.
		checkDateSet(t, p,
			"DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=3\nEXDATE:20260102T080000Z",
			"",
			"2026-01-01T09:00:00Z,2026-01-02T09:00:00Z,2026-01-03T09:00:00Z")
	}
}

// TestDateExdateConcurrent iterates one set with a DATE EXDATE from many
// goroutines; under -race it checks that iteration writes nothing to the set.
func TestDateExdateConcurrent(t *testing.T) {
	s, err := StrToRRuleSet("DTSTART:20260101T090000Z\nRRULE:FREQ=HOURLY;COUNT=60\nEXDATE;VALUE=DATE:20260102\nRDATE;VALUE=DATE:20260110")
	if err != nil {
		t.Fatal(err)
	}
	want := dateOcc(s, 100)
	done := make(chan string)
	for i := 0; i < 8; i++ {
		go func() { done <- dateOcc(s, 100) + s.String() }()
	}
	for i := 0; i < 8; i++ {
		if got := <-done; got != want+s.String() {
			t.Errorf("concurrent iteration differs: %s", got)
		}
	}
}

// TestDateResolverUTCValue: a UTC value under a resolver TZID keeps its UTC
// output, so the round trip keeps the instant.
func TestDateResolverUTCValue(t *testing.T) {
	for _, p := range mapParsers {
		checkDateSet(t, p,
			"DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=3\nRDATE;TZID=Eastern Standard Time:20260110T090000Z\nEXDATE;TZID=Eastern Standard Time:20260102T090000Z",
			"DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=3\nRDATE:20260110T090000Z\nEXDATE:20260102T090000Z",
			"2026-01-01T09:00:00Z,2026-01-03T09:00:00Z,2026-01-10T09:00:00Z")
	}
}

// TestDateExdateDuplicateInstants: an instant survives a DATE EXDATE when any
// representation of it falls on an allowed civil date, whatever the order.
func TestDateExdateDuplicateInstants(t *testing.T) {
	for _, text := range []string{
		"DTSTART:20260102T010000Z\nRRULE:FREQ=DAILY;COUNT=1\nRDATE;TZID=America/New_York:20260101T200000\nEXDATE;VALUE=DATE:20260101",
		"DTSTART;TZID=America/New_York:20260101T200000\nRRULE:FREQ=DAILY;COUNT=1\nRDATE:20260102T010000Z\nEXDATE;VALUE=DATE:20260101",
	} {
		for _, p := range dateModes {
			s, err := p.RRuleSet(text)
			if err != nil {
				t.Fatal(err)
			}
			want := time.Date(2026, 1, 2, 1, 0, 0, 0, time.UTC)
			got := s.All()
			if len(got) != 1 || !got[0].Equal(want) {
				t.Errorf("lenient=%v %q: All = %v", p.Lenient, text, got)
			}
			lo, hi := want.Add(-time.Hour), want.Add(time.Hour)
			if b := s.Between(lo, hi, true); len(b) != 1 || !b[0].Equal(want) {
				t.Errorf("lenient=%v Between = %v", p.Lenient, b)
			}
			if a := s.After(lo, true); !a.Equal(want) {
				t.Errorf("lenient=%v After = %v", p.Lenient, a)
			}
			if b := s.Before(hi, true); !b.Equal(want) {
				t.Errorf("lenient=%v Before = %v", p.Lenient, b)
			}
		}
	}
	// Two RDATEs of one instant, in either order: both excluded dates give
	// nothing; one allowed date keeps it.
	for _, pair := range [][2]string{
		{"RDATE;TZID=America/New_York:20260101T200000", "RDATE:20260102T010000Z"},
		{"RDATE:20260102T010000Z", "RDATE;TZID=America/New_York:20260101T200000"},
	} {
		s, err := StrToRRuleSet("DTSTART:20260101T000000Z\n" + pair[0] + "\n" + pair[1] + "\nEXDATE;VALUE=DATE:20260101")
		if err != nil {
			t.Fatal(err)
		}
		if got := s.All(); len(got) != 1 {
			t.Errorf("%v: %v", pair, got)
		}
	}
}

// TestDateResolverInheritedZone: a floating value inherits a resolved DTSTART
// zone whose Go name the resolver does not know; output writes the TZID as
// read, so the text reparses.
func TestDateResolverInheritedZone(t *testing.T) {
	east := time.FixedZone("InternalEast", -5*3600)
	r := TZIDResolverFunc(func(name string) (*time.Location, error) {
		if name == "Custom:East" {
			return east, nil
		}
		return nil, errors.New("unknown")
	})
	for _, p := range []Parser{{Resolver: r}, {Lenient: true, Resolver: r}} {
		checkDateSet(t, p,
			"DTSTART;TZID=\"Custom:East\":20260101T090000\nRRULE:FREQ=DAILY;COUNT=3\nRDATE:20260110T090000\nEXDATE:20260102T090000",
			"DTSTART;TZID=\"Custom:East\":20260101T090000\nRRULE:FREQ=DAILY;COUNT=3\nRDATE;TZID=\"Custom:East\":20260110T090000\nEXDATE;TZID=\"Custom:East\":20260102T090000",
			"2026-01-01T09:00:00-05:00,2026-01-03T09:00:00-05:00,2026-01-10T09:00:00-05:00")
	}
}

// A DATE RDATE is read in the location in force where it is parsed. When the
// set's DTSTART is written in another zone (an inline DTSTART in a different
// zone, or a DTSTART changed in code), writing the value as DATE would move
// it, so it is written as a date-time, as v1.11.1 did. A DATE EXDATE matches
// by civil date alone and stays DATE.
func TestDateRDateFollowsWrittenAnchor(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip(err)
	}
	lines := []string{
		"RRULE:FREQ=DAILY;COUNT=3;DTSTART=20260101T090000Z",
		"RDATE;VALUE=DATE:20260110",
		"EXDATE;VALUE=DATE:20260102",
	}
	for _, p := range []Parser{{}, {Lenient: true}} {
		s, err := p.RRuleSetFromLines(lines, ny)
		if err != nil {
			t.Fatal(err)
		}
		want := s.All()
		text := s.String()
		if !strings.Contains(text, "RDATE;TZID=America/New_York:20260110T000000") || !strings.Contains(text, "EXDATE;VALUE=DATE:20260102") {
			t.Errorf("lenient=%v: text %q", p.Lenient, text)
		}
		again, err := p.RRuleSetFromLines(strings.Split(text, "\n"), ny)
		if err != nil {
			t.Fatal(err)
		}
		if got := again.All(); !sameInstants(got, want) {
			t.Errorf("lenient=%v: round trip %v, want %v", p.Lenient, got, want)
		}
		if again.String() != text {
			t.Errorf("lenient=%v: text not stable: %q then %q", p.Lenient, text, again.String())
		}
	}

	// Changing the DTSTART zone in code after parsing.
	s, err := StrToRRuleSet("DTSTART;TZID=America/New_York:20260101T090000\nRRULE:FREQ=DAILY;COUNT=2\nRDATE;VALUE=DATE:20260110")
	if err != nil {
		t.Fatal(err)
	}
	if text := s.String(); !strings.Contains(text, "RDATE;VALUE=DATE:20260110") {
		t.Errorf("same zone: %q", text)
	}
	s.DTStart(time.Date(2026, 1, 1, 14, 0, 0, 0, time.UTC))
	again, err := StrToRRuleSet(s.String())
	if err != nil {
		t.Fatal(err)
	}
	if got, want := again.All(), s.All(); !sameInstants(got, want) {
		t.Errorf("after DTStart: round trip %v, want %v (text %q)", got, want, s.String())
	}
}

// The fallback keeps the RDATE's zone, so its date still meets a DATE
// EXDATE, east of UTC and in year 0 too. A location equal to the DTSTART's
// but not the same value keeps DATE. A resolver-supplied zone is resolved
// again by the same Parser.
func TestDateRDateFallbackReadsBack(t *testing.T) {
	fixed := time.FixedZone("InternalEast", -5*3600)
	etc, err1 := time.LoadLocation("Etc/UTC")
	tokyo, err2 := time.LoadLocation("Asia/Tokyo")
	if err1 != nil || err2 != nil {
		t.Skip(err1, err2)
	}
	for _, c := range []struct {
		loc   *time.Location
		lines []string
		want  string
	}{
		{etc, []string{"RDATE;VALUE=DATE:20260110"}, "RDATE;VALUE=DATE:20260110"},
		{tokyo, []string{"RDATE;VALUE=DATE:20260110", "EXDATE;VALUE=DATE:20260110"}, "RDATE;TZID=Asia/Tokyo:20260110T000000"},
		{tokyo, []string{"RDATE;VALUE=DATE:20260110", "EXDATE;VALUE=DATE:20260109"}, "RDATE;TZID=Asia/Tokyo:20260110T000000"},
		{tokyo, []string{"RDATE;VALUE=DATE:00000101", "EXDATE;VALUE=DATE:00000101"}, "RDATE;TZID=Asia/Tokyo:00000101T000000"},
	} {
		lines := append([]string{"RRULE:FREQ=DAILY;COUNT=1;DTSTART=20260101T090000Z"}, c.lines...)
		s, err := Parser{}.RRuleSetFromLines(lines, c.loc)
		if err != nil {
			t.Fatal(err)
		}
		text := s.String()
		if !strings.Contains(text, c.want) {
			t.Errorf("%v: text %q, want %s", c.loc, text, c.want)
		}
		again, err := Parser{}.RRuleSetFromLines(strings.Split(text, "\n"), c.loc)
		if err != nil {
			t.Fatalf("%v: %v", c.loc, err)
		}
		if !sameInstants(again.All(), s.All()) {
			t.Errorf("%v: round trip %v, want %v", c.loc, again.All(), s.All())
		}
	}

	// A resolver-backed DTSTART replaced in code.
	p := Parser{Resolver: TZIDResolverFunc(func(string) (*time.Location, error) { return fixed, nil })}
	s, err := p.RRuleSet("DTSTART;TZID=Custom:20260101T090000\nRRULE:FREQ=DAILY;COUNT=1\nRDATE;VALUE=DATE:20260110")
	if err != nil {
		t.Fatal(err)
	}
	s.DTStart(time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC))
	again, err := p.RRuleSet(s.String())
	if err != nil {
		t.Fatalf("%q: %v", s.String(), err)
	}
	if !sameInstants(again.All(), s.All()) {
		t.Errorf("resolver: round trip %v, want %v (text %q)", again.All(), s.All(), s.String())
	}
}

// A date skipped in either zone would read back as another civil date and
// change what a DATE EXDATE excludes, so the RDATE keeps its own zone. Apia
// skipped 2011-12-30; Kiritimati's midnight that day is Apia's on the 29th.
func TestDateRDateSkippedDateInAnchorZone(t *testing.T) {
	k, err1 := time.LoadLocation("Pacific/Kiritimati")
	a, err2 := time.LoadLocation("Pacific/Apia")
	if err1 != nil || err2 != nil {
		t.Skip(err1, err2)
	}
	p := Parser{}
	for _, z := range []struct{ read, anchor *time.Location }{{k, a}, {a, k}} {
		newSet := func() *Set {
			s, err := p.RRuleSetFromLines([]string{"RDATE;VALUE=DATE:20111230", "EXDATE;VALUE=DATE:20111230"}, z.read)
			if err != nil {
				t.Fatal(err)
			}
			return s
		}
		viaDTStart := newSet()
		viaDTStart.DTStart(time.Date(2026, 1, 1, 9, 0, 0, 0, z.anchor))
		viaRRule := newSet()
		r, err := NewRRule(ROption{Freq: DAILY, Count: 1, Dtstart: time.Date(2026, 1, 1, 9, 0, 0, 0, z.anchor)})
		if err != nil {
			t.Fatal(err)
		}
		viaRRule.RRule(r)
		for name, s := range map[string]*Set{"DTStart": viaDTStart, "RRule": viaRRule} {
			text := s.String()
			if strings.Contains(text, "RDATE;VALUE=DATE") {
				t.Errorf("%v->%v %s: text %q", z.read, z.anchor, name, text)
			}
			again, err := p.RRuleSetFromLines(strings.Split(text, "\n"), z.read)
			if err != nil {
				t.Fatalf("%v->%v %s: %v", z.read, z.anchor, name, err)
			}
			if !sameInstants(again.All(), s.All()) {
				t.Errorf("%v->%v %s: round trip %v, want %v (text %q)", z.read, z.anchor, name, again.All(), s.All(), text)
			}
		}
	}
}

func sameInstants(a, b []time.Time) bool {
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
