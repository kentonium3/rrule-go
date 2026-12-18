package rrule

import (
	"context"
	"strings"
	"testing"
	"time"
	"unsafe"
)

// Tests for RDATE values of type PERIOD (RFC 5545 sections 3.3.6, 3.3.9 and
// 3.8.5.2; kentonium3/rrule-go#56). A period's start is an RDATE occurrence;
// its end is validated and written back.

var periodModes = []Parser{{}, {Lenient: true}}

func utcTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

func utcTimes(ss ...string) []time.Time {
	ts := make([]time.Time, len(ss))
	for i, s := range ss {
		ts[i] = utcTime(s)
	}
	return ts
}

// periodsOf returns the period metadata of each RDATE, nil for a value
// without one.
func periodsOf(s *Set) []*periodEnd {
	ps := make([]*periodEnd, len(s.rdate))
	for i, t := range s.rdate {
		if p := parsedAt(s.rdateParsed, i); p.valid(t) {
			ps[i] = p.period
		}
	}
	return ps
}

// samePeriods reports whether two sets' RDATEs have the same start instants
// and the same end instants or duration texts.
func samePeriods(a, b *Set) bool {
	if !sameInstants(a.GetRDate(), b.GetRDate()) {
		return false
	}
	pa, pb := periodsOf(a), periodsOf(b)
	for i := range pa {
		switch {
		case pa[i] == nil || pb[i] == nil:
			if pa[i] != pb[i] {
				return false
			}
		case pa[i].duration != pb[i].duration:
			return false
		case pa[i].duration == "" && !pa[i].end.Equal(pb[i].end):
			return false
		}
	}
	return true
}

type periodFixture struct {
	name   string
	text   string
	want   []time.Time // All()
	output string      // String(), when pinned
	ends   []string    // each RDATE's end instant (RFC 3339) or duration text
}

var periodFixtures = []periodFixture{
	{
		name: "explicit-end",
		text: "DTSTART:20260101T090000Z\nRRULE:FREQ=WEEKLY;COUNT=2\nRDATE;VALUE=PERIOD:20260110T090000Z/20260110T100000Z",
		want: utcTimes("2026-01-01T09:00:00Z", "2026-01-08T09:00:00Z", "2026-01-10T09:00:00Z"),
		output: "DTSTART:20260101T090000Z\nRRULE:FREQ=WEEKLY;COUNT=2\n" +
			"RDATE;VALUE=PERIOD:20260110T090000Z/20260110T100000Z",
		ends: []string{"2026-01-10T10:00:00Z"},
	},
	{
		name: "duration",
		text: "DTSTART:20260101T090000Z\nRRULE:FREQ=WEEKLY;COUNT=2\nRDATE;VALUE=PERIOD:20260110T090000Z/PT1H",
		want: utcTimes("2026-01-01T09:00:00Z", "2026-01-08T09:00:00Z", "2026-01-10T09:00:00Z"),
		output: "DTSTART:20260101T090000Z\nRRULE:FREQ=WEEKLY;COUNT=2\n" +
			"RDATE;VALUE=PERIOD:20260110T090000Z/PT1H",
		ends: []string{"PT1H"},
	},
	{
		name: "tzid-berlin",
		text: "DTSTART:20260101T090000Z\nRRULE:FREQ=WEEKLY;COUNT=2\nRDATE;TZID=Europe/Berlin;VALUE=PERIOD:20260110T090000/20260110T100000",
		want: utcTimes("2026-01-01T09:00:00Z", "2026-01-08T09:00:00Z", "2026-01-10T08:00:00Z"),
		output: "DTSTART:20260101T090000Z\nRRULE:FREQ=WEEKLY;COUNT=2\n" +
			"RDATE;VALUE=PERIOD;TZID=Europe/Berlin:20260110T090000/20260110T100000",
		ends: []string{"2026-01-10T09:00:00Z"},
	},
	{
		name: "tzid-quoted-lower-case",
		text: "DTSTART:20260101T090000Z\nRRULE:FREQ=WEEKLY;COUNT=2\nrdate;tzid=\"Europe/Berlin\";value=period:20260110t090000/pt1h",
		want: utcTimes("2026-01-01T09:00:00Z", "2026-01-08T09:00:00Z", "2026-01-10T08:00:00Z"),
		output: "DTSTART:20260101T090000Z\nRRULE:FREQ=WEEKLY;COUNT=2\n" +
			"RDATE;VALUE=PERIOD;TZID=Europe/Berlin:20260110T090000/PT1H",
		ends: []string{"PT1H"},
	},
	{
		name: "floating-zoned-dtstart",
		text: "DTSTART;TZID=America/New_York:20260101T090000\nRRULE:FREQ=WEEKLY;COUNT=2\nRDATE;VALUE=PERIOD:20260110T090000/PT2H",
		want: utcTimes("2026-01-01T14:00:00Z", "2026-01-08T14:00:00Z", "2026-01-10T14:00:00Z"),
		output: "DTSTART;TZID=America/New_York:20260101T090000\nRRULE:FREQ=WEEKLY;COUNT=2\n" +
			"RDATE;VALUE=PERIOD;TZID=America/New_York:20260110T090000/PT2H",
		ends: []string{"PT2H"},
	},
	{
		name: "floating-explicit-end",
		text: "DTSTART;TZID=America/New_York:20260101T090000\nRRULE:FREQ=WEEKLY;COUNT=2\nRDATE;VALUE=PERIOD:20260110T090000/20260110T113000",
		want: utcTimes("2026-01-01T14:00:00Z", "2026-01-08T14:00:00Z", "2026-01-10T14:00:00Z"),
		output: "DTSTART;TZID=America/New_York:20260101T090000\nRRULE:FREQ=WEEKLY;COUNT=2\n" +
			"RDATE;VALUE=PERIOD;TZID=America/New_York:20260110T090000/20260110T113000",
		ends: []string{"2026-01-10T16:30:00Z"},
	},
	{
		name: "three-values",
		text: "DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=1\n" +
			"RDATE;VALUE=PERIOD:20260110T090000Z/PT1H,20260111T090000Z/20260111T100000Z,20260112T090000Z/P1D",
		want: utcTimes("2026-01-01T09:00:00Z", "2026-01-10T09:00:00Z", "2026-01-11T09:00:00Z", "2026-01-12T09:00:00Z"),
		output: "DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=1\n" +
			"RDATE;VALUE=PERIOD:20260110T090000Z/PT1H\n" +
			"RDATE;VALUE=PERIOD:20260111T090000Z/20260111T100000Z\n" +
			"RDATE;VALUE=PERIOD:20260112T090000Z/P1D",
		ends: []string{"PT1H", "2026-01-11T10:00:00Z", "P1D"},
	},
	{
		// Starts equal to an RRULE occurrence and to another RDATE appear once.
		name: "duplicates",
		text: "DTSTART:20260101T090000Z\nRRULE:FREQ=WEEKLY;COUNT=2\n" +
			"RDATE;VALUE=PERIOD:20260108T090000Z/PT1H\nRDATE:20260115T090000Z\nRDATE;VALUE=PERIOD:20260115T090000Z/PT30M",
		want: utcTimes("2026-01-01T09:00:00Z", "2026-01-08T09:00:00Z", "2026-01-15T09:00:00Z"),
		ends: []string{"PT1H", "", "PT30M"},
	},
	{
		// An EXDATE equal to a period's start removes it.
		name: "exdate",
		text: "DTSTART:20260101T090000Z\nRRULE:FREQ=WEEKLY;COUNT=2\n" +
			"RDATE;VALUE=PERIOD:20260110T090000Z/PT1H,20260111T090000Z/PT1H\nEXDATE:20260110T090000Z",
		want: utcTimes("2026-01-01T09:00:00Z", "2026-01-08T09:00:00Z", "2026-01-11T09:00:00Z"),
		ends: []string{"PT1H", "PT1H"},
	},
	{
		// Codex's example: the start is UTC, so the Berlin end is written in
		// UTC and keeps its instant.
		name: "utc-start-berlin-end",
		text: "DTSTART:20260101T090000Z\nRRULE:FREQ=WEEKLY;COUNT=2\nRDATE;TZID=Europe/Berlin;VALUE=PERIOD:20260110T090000Z/20260110T110000",
		want: utcTimes("2026-01-01T09:00:00Z", "2026-01-08T09:00:00Z", "2026-01-10T09:00:00Z"),
		output: "DTSTART:20260101T090000Z\nRRULE:FREQ=WEEKLY;COUNT=2\n" +
			"RDATE;VALUE=PERIOD:20260110T090000Z/20260110T100000Z",
		ends: []string{"2026-01-10T10:00:00Z"},
	},
	{
		// A zoned start with a UTC end keeps the end in UTC.
		name: "berlin-start-utc-end",
		text: "DTSTART:20260101T090000Z\nRRULE:FREQ=WEEKLY;COUNT=2\nRDATE;TZID=Europe/Berlin;VALUE=PERIOD:20260110T090000/20260110T100000Z",
		want: utcTimes("2026-01-01T09:00:00Z", "2026-01-08T09:00:00Z", "2026-01-10T08:00:00Z"),
		output: "DTSTART:20260101T090000Z\nRRULE:FREQ=WEEKLY;COUNT=2\n" +
			"RDATE;VALUE=PERIOD;TZID=Europe/Berlin:20260110T090000/20260110T100000Z",
		ends: []string{"2026-01-10T10:00:00Z"},
	},
	{
		// Edge case: Berlin fold. The start is the first 02:30 (00:30Z); the
		// end is 01:00Z, so the period is valid.
		name: "berlin-fold",
		text: "DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=1\nRDATE;TZID=Europe/Berlin;VALUE=PERIOD:20261025T023000/20261025T010000Z",
		want: utcTimes("2026-01-01T09:00:00Z", "2026-10-25T00:30:00Z"),
		output: "DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=1\n" +
			"RDATE;VALUE=PERIOD;TZID=Europe/Berlin:20261025T023000/20261025T010000Z",
		ends: []string{"2026-10-25T01:00:00Z"},
	},
	{
		// Edge case: New York gap. 02:30 does not exist and uses the offset
		// before the gap (07:30Z), written back as 03:30 EDT.
		name: "new-york-gap",
		text: "DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=1\nRDATE;TZID=America/New_York;VALUE=PERIOD:20260308T013000/20260308T023000",
		want: utcTimes("2026-01-01T09:00:00Z", "2026-03-08T06:30:00Z"),
		output: "DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=1\n" +
			"RDATE;VALUE=PERIOD;TZID=America/New_York:20260308T013000/20260308T033000",
		ends: []string{"2026-03-08T07:30:00Z"},
	},
	{
		// Edge case: the end is Go's zero time.
		name:   "zero-time-end",
		text:   "RDATE;VALUE=PERIOD:00000101T000000Z/00010101T000000Z",
		want:   []time.Time{time.Date(0, 1, 1, 0, 0, 0, 0, time.UTC)},
		output: "RDATE;VALUE=PERIOD:00000101T000000Z/00010101T000000Z",
		ends:   []string{"0001-01-01T00:00:00Z"},
	},
}

func checkPeriodEnds(t *testing.T, label string, s *Set, ends []string) {
	t.Helper()
	ps := periodsOf(s)
	if len(ps) != len(ends) {
		t.Errorf("%s: %d RDATEs, want %d", label, len(ps), len(ends))
		return
	}
	for i, want := range ends {
		p := ps[i]
		switch {
		case want == "":
			if p != nil {
				t.Errorf("%s: RDATE %d has a period %+v, want none", label, i, *p)
			}
		case p == nil:
			t.Errorf("%s: RDATE %d has no period, want %s", label, i, want)
		case strings.HasPrefix(want, "P") || strings.HasPrefix(want, "+"):
			if p.duration != want {
				t.Errorf("%s: RDATE %d duration %q, want %q", label, i, p.duration, want)
			}
		default:
			if p.duration != "" || !p.end.Equal(utcTime(want)) {
				t.Errorf("%s: RDATE %d end %s (duration %q), want %s", label, i,
					p.end.UTC().Format(time.RFC3339), p.duration, want)
			}
		}
	}
}

// TestPeriodAccepted covers User Story 1 and the accepted edge cases.
func TestPeriodAccepted(t *testing.T) {
	for _, f := range periodFixtures {
		f := f
		t.Run(f.name, func(t *testing.T) {
			for _, p := range periodModes {
				s, err := p.RRuleSet(f.text)
				if err != nil {
					t.Errorf("lenient=%v: %v", p.Lenient, err)
					continue
				}
				if got := s.All(); !sameInstants(got, f.want) {
					t.Errorf("lenient=%v All() = %v, want %v", p.Lenient, got, f.want)
				}
				checkPeriodEnds(t, "lenient="+boolText(p.Lenient), s, f.ends)
				if f.output != "" {
					if got := s.String(); got != f.output {
						t.Errorf("lenient=%v String():\n got %q\nwant %q", p.Lenient, got, f.output)
					}
				}
			}
		})
	}
}

func boolText(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// TestPeriodQueries checks that every query path sees a period's start.
func TestPeriodQueries(t *testing.T) {
	text := periodFixtures[0].text
	start := utcTime("2026-01-10T09:00:00Z")
	for _, p := range periodModes {
		s, err := p.RRuleSet(text)
		if err != nil {
			t.Fatalf("lenient=%v: %v", p.Lenient, err)
		}
		if got := s.Between(utcTime("2026-01-09T00:00:00Z"), utcTime("2026-01-11T00:00:00Z"), true); !sameInstants(got, []time.Time{start}) {
			t.Errorf("lenient=%v Between = %v", p.Lenient, got)
		}
		if got := s.After(utcTime("2026-01-09T00:00:00Z"), false); !got.Equal(start) {
			t.Errorf("lenient=%v After = %v", p.Lenient, got)
		}
		if got := s.Before(utcTime("2026-01-11T00:00:00Z"), false); !got.Equal(start) {
			t.Errorf("lenient=%v Before = %v", p.Lenient, got)
		}
		if got := s.AfterN(utcTime("2026-01-02T00:00:00Z"), 2, false); !sameInstants(got, utcTimes("2026-01-08T09:00:00Z", "2026-01-10T09:00:00Z")) {
			t.Errorf("lenient=%v AfterN = %v", p.Lenient, got)
		}
		if n, err := s.Count(); n != 3 || err != nil {
			t.Errorf("lenient=%v Count = %d, %v", p.Lenient, n, err)
		}
		if !s.Contains(start) {
			t.Errorf("lenient=%v Contains(%v) = false", p.Lenient, start)
		}
		next, errf := s.IteratorContext(context.Background())
		var got []time.Time
		for v, ok := next(); ok; v, ok = next() {
			got = append(got, v)
		}
		if errf() != nil || !sameInstants(got, periodFixtures[0].want) {
			t.Errorf("lenient=%v IteratorContext = %v, %v", p.Lenient, got, errf())
		}
	}
}

const periodSetPrefix = "DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=1\n"

// TestPeriodDurations checks the RFC 5545 section 3.3.6 duration grammar.
func TestPeriodDurations(t *testing.T) {
	nines := strings.Repeat("9", 40)
	accepted := []struct{ in, written string }{
		{"PT1H", "PT1H"},
		{"+PT1H", "+PT1H"},
		{"pt1h", "PT1H"},
		{"P1D", "P1D"},
		{"P2W", "P2W"},
		{"P1DT2H", "P1DT2H"},
		{"PT1H30M", "PT1H30M"},
		{"PT1H30M15S", "PT1H30M15S"},
		{"PT0H1M", "PT0H1M"},
		{"PT01H", "PT01H"},
		{"PT30M", "PT30M"},
		{"PT45S", "PT45S"},
		{"P0DT0H0M1S", "P0DT0H0M1S"},
		{"PT" + nines + "S", "PT" + nines + "S"},
	}
	for _, c := range accepted {
		for _, p := range periodModes {
			text := periodSetPrefix + "RDATE;VALUE=PERIOD:20260110T090000Z/" + c.in
			s, err := p.RRuleSet(text)
			if err != nil {
				t.Errorf("%q lenient=%v: %v", c.in, p.Lenient, err)
				continue
			}
			checkPeriodEnds(t, c.in, s, []string{c.written})
			want := periodSetPrefix + "RDATE;VALUE=PERIOD:20260110T090000Z/" + c.written
			if got := s.String(); got != want {
				t.Errorf("%q lenient=%v String() = %q, want %q", c.in, p.Lenient, got, want)
			}
		}
	}

	rejected := []struct{ in, reason string }{
		{"P0D", "duration is zero"},
		{"PT0S", "duration is zero"},
		{"P0W", "duration is zero"},
		{"PT0H0M0S", "duration is zero"},
		{"-PT1H", "duration is negative"},
		{"-P0D", "duration is negative"},
		{"PT", "bad period duration"},
		{"P", "bad period duration"},
		{"+P", "bad period duration"},
		{"P1H", "bad period duration"},
		{"P1W2D", "bad period duration"},
		{"P1DT", "bad period duration"},
		{"PT1H2H", "bad period duration"},
		{"PT1M1H", "bad period duration"},
		// RFC 5545 section 3.3.6: dur-hour = 1*DIGIT "H" [dur-minute], so
		// seconds cannot follow hours directly.
		{"PT0H1S", "bad period duration"},
		{"P1.5D", "bad period duration"},
		{"PDT1H", "bad period duration"},
		{"P1D1D", "bad period duration"},
		{"P1Y", "bad period duration"},
		{"++PT1H", "bad period duration"},
		{"PT1 H", "bad period duration"},
		{"PT1H,", "bad period"},
		{"", "bad period"},
	}
	for _, c := range rejected {
		for _, p := range periodModes {
			text := periodSetPrefix + "RDATE;VALUE=PERIOD:20260110T090000Z/" + c.in
			checkPeriodError(t, p, text, c.reason)
		}
	}
}

func checkPeriodError(t *testing.T, p Parser, text, reason string) {
	t.Helper()
	_, err := p.RRuleSet(text)
	switch {
	case err == nil:
		t.Errorf("lenient=%v %q: accepted, want an error containing %q", p.Lenient, text, reason)
	case strings.Contains(err.Error(), "unsupported VALUE=PERIOD"):
		t.Errorf("lenient=%v %q: %v, want the period error %q", p.Lenient, text, err, reason)
	case !strings.HasPrefix(err.Error(), "RDATE: ") || !strings.Contains(err.Error(), reason):
		t.Errorf("lenient=%v %q: %v, want an RDATE error containing %q", p.Lenient, text, err, reason)
	}
}

// TestPeriodRejected checks the rejections in both modes.
func TestPeriodRejected(t *testing.T) {
	cases := []struct{ name, line, reason string }{
		{"empty-value", "RDATE;VALUE=PERIOD:", "bad period"},
		{"empty-start", "RDATE;VALUE=PERIOD:/PT1H", "bad period"},
		{"empty-end", "RDATE;VALUE=PERIOD:20260110T090000Z/", "bad period"},
		{"empty-item", "RDATE;VALUE=PERIOD:20260110T090000Z/PT1H,", "bad period"},
		{"no-slash", "RDATE;VALUE=PERIOD:20260110T090000Z", "bad period"},
		{"two-slashes", "RDATE;VALUE=PERIOD:20260110T090000Z/PT1H/PT2H", "bad period"},
		{"bare-date-time-in-list", "RDATE;VALUE=PERIOD:20260110T090000Z/PT1H,20260111T090000Z", "bad period"},
		{"date-start", "RDATE;VALUE=PERIOD:20260110/PT1H", "period start is a DATE"},
		{"date-end", "RDATE;VALUE=PERIOD:20260110T090000Z/20260111", "period end is a DATE"},
		{"bad-start", "RDATE;VALUE=PERIOD:20261310T090000Z/PT1H", "bad period start"},
		{"bad-end", "RDATE;VALUE=PERIOD:20260110T090000Z/20260110T250000Z", "bad period end"},
		{"colon-in-duration", "RDATE;VALUE=PERIOD:20260110T090000Z/PT1:00H", "bad period"},
		{"colon-in-start", "RDATE;VALUE=PERIOD:20260110T09:00:00Z/PT1H", "bad period"},
		{"space-before-slash", "RDATE;VALUE=PERIOD:20260110T090000Z /PT1H", "bad period start"},
		{"space-after-slash", "RDATE;VALUE=PERIOD:20260110T090000Z/ 20260110T100000Z", "bad period end"},
		{"space-before-duration", "RDATE;VALUE=PERIOD:20260110T090000Z/ PT1H", "bad period end"},
		{"end-equals-start", "RDATE;VALUE=PERIOD:20260110T090000Z/20260110T090000Z", "period end is not after its start"},
		{"end-before-start", "RDATE;VALUE=PERIOD:20260110T100000Z/20260110T090000Z", "period end is not after its start"},
		// The digits ascend, but the end (Berlin 02:30, first occurrence,
		// 00:30Z) is before the start (01:30Z).
		{"fold-ordered-reversal", "RDATE;TZID=Europe/Berlin;VALUE=PERIOD:20261025T013000Z/20261025T023000", "period end is not after its start"},
		// The New York gap: the start 02:30 resolves with the offset before
		// the gap (07:30Z), so the end 03:15 EDT (07:15Z) is before it.
		{"gap-ordered-reversal", "RDATE;TZID=America/New_York;VALUE=PERIOD:20260308T023000/20260308T031500", "period end is not after its start"},
		{"value-period-then-date-time", "RDATE;VALUE=PERIOD;VALUE=DATE-TIME:20260110T090000Z/PT1H", "only VALUE parameter"},
		{"value-date-time-then-period", "RDATE;VALUE=DATE-TIME;VALUE=PERIOD:20260110T090000Z/PT1H", "only VALUE parameter"},
		{"value-period-twice", "RDATE;VALUE=PERIOD;value=period:20260110T090000Z/PT1H", "only VALUE parameter"},
	}
	for _, c := range cases {
		for _, p := range periodModes {
			checkPeriodError(t, p, periodSetPrefix+c.line, c.reason)
		}
	}
}

// TestPeriodPreserved pins the paths that keep rejecting PERIOD and
// the legacy VALUE handling, each with a positive control on the
// same value.
func TestPeriodPreserved(t *testing.T) {
	value := "VALUE=PERIOD:20260110T090000Z/PT1H"
	for _, p := range periodModes {
		// Positive control: RDATE accepts the value.
		if _, err := p.RRuleSet(periodSetPrefix + "RDATE;" + value); err != nil {
			t.Errorf("lenient=%v RDATE control: %v", p.Lenient, err)
		}
		_, err := p.RRuleSet(periodSetPrefix + "EXDATE;" + value)
		if err == nil || err.Error() != "EXDATE: unsupported VALUE=PERIOD" {
			t.Errorf("lenient=%v EXDATE: %v, want EXDATE: unsupported VALUE=PERIOD", p.Lenient, err)
		}

		// Legacy VALUE handling without PERIOD: duplicates and a mismatched
		// declaration stay accepted.
		for _, line := range []string{
			"RDATE;VALUE=DATE-TIME;VALUE=DATE-TIME:20260110T090000Z",
			"RDATE;VALUE=DATE;VALUE=DATE-TIME:20260110T090000Z",
			"RDATE;VALUE=DATE:20260110T090000Z",
		} {
			s, err := p.RRuleSet(periodSetPrefix + line)
			if err != nil {
				t.Errorf("lenient=%v %q: %v", p.Lenient, line, err)
				continue
			}
			want := periodSetPrefix + "RDATE:20260110T090000Z"
			if got := s.String(); got != want {
				t.Errorf("lenient=%v %q String() = %q, want %q", p.Lenient, line, got, want)
			}
		}
		// Another VALUE stays unsupported.
		if _, err := p.RRuleSet(periodSetPrefix + "RDATE;VALUE=BINARY:AAAA"); err == nil || err.Error() != "RDATE: unsupported VALUE=BINARY" {
			t.Errorf("lenient=%v VALUE=BINARY: %v", p.Lenient, err)
		}
	}
	for _, in := range []string{value, "value=period:20260110T090000Z/20260110T100000Z"} {
		if _, err := StrToDates(in); err == nil || err.Error() != "unsupported VALUE="+in[6:12] {
			t.Errorf("StrToDates(%q): %v", in, err)
		}
		if _, err := StrToDatesInLoc(in, time.UTC); err == nil || !strings.HasPrefix(err.Error(), "unsupported VALUE=") {
			t.Errorf("StrToDatesInLoc(%q): %v", in, err)
		}
	}
}

// TestPeriodRoundTrip checks that String() output parses back to the same
// occurrences, start and end instants, and text.
func TestPeriodRoundTrip(t *testing.T) {
	for _, f := range periodFixtures {
		for _, p := range periodModes {
			s, err := p.RRuleSet(f.text)
			if err != nil {
				t.Errorf("%s lenient=%v: %v", f.name, p.Lenient, err)
				continue
			}
			checkPeriodRoundTrip(t, f.name, p, nil, s)
		}
	}

	// A non-UTC default location: floating values are read in it and
	// written with its TZID, so the text reads back in any default location.
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	lines := []string{"RDATE;VALUE=PERIOD:20260110T090000/20260110T100000,20260111T090000/20260111T090000Z,20260112T090000Z/20260112T110000"}
	for _, p := range periodModes {
		s, err := p.RRuleSetFromLines(lines, berlin)
		if err != nil {
			t.Fatalf("lenient=%v: %v", p.Lenient, err)
		}
		want := "RDATE;VALUE=PERIOD;TZID=Europe/Berlin:20260110T090000/20260110T100000\n" +
			"RDATE;VALUE=PERIOD;TZID=Europe/Berlin:20260111T090000/20260111T090000Z\n" +
			"RDATE;VALUE=PERIOD:20260112T090000Z/20260112T100000Z"
		if got := s.String(); got != want {
			t.Errorf("lenient=%v default Berlin String():\n got %q\nwant %q", p.Lenient, got, want)
		}
		checkPeriodRoundTrip(t, "default-berlin", p, berlin, s)
		checkPeriodRoundTrip(t, "default-berlin-read-in-utc", p, time.UTC, s)
	}
}

func checkPeriodRoundTrip(t *testing.T, label string, p Parser, loc *time.Location, s *Set) {
	t.Helper()
	out := s.String()
	var again *Set
	var err error
	if loc == nil {
		again, err = p.RRuleSet(out)
	} else {
		again, err = p.RRuleSetFromLines(strings.Split(out, "\n"), loc)
	}
	if err != nil {
		t.Errorf("%s lenient=%v reparse(%q): %v", label, p.Lenient, out, err)
		return
	}
	if !sameInstants(again.All(), s.All()) {
		t.Errorf("%s lenient=%v: occurrences changed: %v, want %v", label, p.Lenient, again.All(), s.All())
	}
	if !samePeriods(again, s) {
		t.Errorf("%s lenient=%v: period instants changed after reparse of %q", label, p.Lenient, out)
	}
	if got := again.String(); got != out {
		t.Errorf("%s lenient=%v: String() changed:\n got %q\nwant %q", label, p.Lenient, got, out)
	}
}

// TestPeriodLocationExceptions documents the round-trip exception: a location whose written TZID does not load to the same rules.
func TestPeriodLocationExceptions(t *testing.T) {
	for _, p := range periodModes {
		// A fixed zone whose name does not load: the floating DTSTART is
		// written floating, but the period is written with TZID=CustomEast,
		// so the text cannot be read back, as for any floating RDATE in that
		// zone.
		east := time.FixedZone("CustomEast", -18000)
		s, err := p.RRuleSetFromLines([]string{
			"DTSTART:20260101T090000", "RRULE:FREQ=DAILY;COUNT=1",
			"RDATE;VALUE=PERIOD:20260110T090000/20260110T100000",
		}, east)
		if err != nil {
			t.Fatalf("CustomEast lenient=%v: %v", p.Lenient, err)
		}
		out := s.String()
		want := "DTSTART:20260101T090000\nRRULE:FREQ=DAILY;COUNT=1\n" +
			"RDATE;VALUE=PERIOD;TZID=CustomEast:20260110T090000/20260110T100000"
		if out != want {
			t.Errorf("CustomEast lenient=%v String() = %q, want %q", p.Lenient, out, want)
		}
		if _, err := p.RRuleSet(out); err == nil {
			t.Errorf("CustomEast lenient=%v: reparse succeeded; the documented outcome is a TZID error", p.Lenient)
		}

		// A fixed zone named like a real zone: CET loads with summer time,
		// so a July period written in it reads back an hour earlier, start
		// and end alike.
		cet := time.FixedZone("CET", 3600)
		s, err = p.RRuleSetFromLines([]string{
			"DTSTART:20260701T090000", "RRULE:FREQ=DAILY;COUNT=1",
			"RDATE;VALUE=PERIOD:20260710T090000/20260710T100000",
		}, cet)
		if err != nil {
			t.Fatalf("CET lenient=%v: %v", p.Lenient, err)
		}
		out = s.String()
		again, err := p.RRuleSet(out)
		if err != nil {
			t.Fatalf("CET lenient=%v reparse(%q): %v", p.Lenient, out, err)
		}
		if got := instantString(s.GetRDate()[0]); got != "2026-07-10T08:00:00Z" {
			t.Errorf("CET lenient=%v start %s, want 2026-07-10T08:00:00Z", p.Lenient, got)
		}
		if got := instantString(again.GetRDate()[0]); got != "2026-07-10T07:00:00Z" {
			t.Errorf("CET lenient=%v reparsed start %s, want 2026-07-10T07:00:00Z (documented shift)", p.Lenient, got)
		}
		if pe := periodsOf(again)[0]; pe == nil || instantString(pe.end) != "2026-07-10T08:00:00Z" {
			t.Errorf("CET lenient=%v reparsed end %+v, want 2026-07-10T08:00:00Z (documented shift)", p.Lenient, pe)
		}

		// A resolver alias: the TZID is written as read, so the same Parser
		// reads the text back unchanged, for a TZID value and for a floating
		// value inheriting the resolved DTSTART zone.
		rp := p
		rp.Resolver = transitionResolver
		for _, text := range []string{
			"DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=1\n" +
				"RDATE;TZID=Berlin Alias;VALUE=PERIOD:20260710T090000/20260710T100000,20261025T023000/PT1H",
			"DTSTART;TZID=Berlin Alias:20260101T090000\nRRULE:FREQ=DAILY;COUNT=1\n" +
				"RDATE;VALUE=PERIOD:20260710T090000/20260710T100000Z,20261025T023000/20261025T023000Z",
		} {
			s, err := rp.RRuleSet(text)
			if err != nil {
				t.Errorf("resolver lenient=%v %q: %v", p.Lenient, text, err)
				continue
			}
			if !strings.Contains(s.String(), "RDATE;VALUE=PERIOD;TZID=Berlin Alias:") {
				t.Errorf("resolver lenient=%v String() = %q", p.Lenient, s.String())
			}
			checkPeriodRoundTrip(t, "resolver", rp, nil, s)
		}
	}
}

// TestPeriodMetadata pins how periods follow the Set's RDATE setters.
func TestPeriodMetadata(t *testing.T) {
	text := periodFixtures[6].text // three values
	for _, p := range periodModes {
		s, err := p.RRuleSet(text)
		if err != nil {
			t.Fatal(err)
		}
		out := s.String()

		// Clone writes the same periods.
		if got := s.Clone().String(); got != out {
			t.Errorf("lenient=%v Clone().String() = %q, want %q", p.Lenient, got, out)
		}

		// GetRDate returns the starts.
		if got := s.GetRDate(); !sameInstants(got, utcTimes("2026-01-10T09:00:00Z", "2026-01-11T09:00:00Z", "2026-01-12T09:00:00Z")) {
			t.Errorf("lenient=%v GetRDate() = %v", p.Lenient, got)
		}

		// RDate appends a date-time and keeps the existing periods.
		c := s.Clone()
		c.RDate(utcTime("2026-01-20T09:00:00Z"))
		if got, want := c.String(), out+"\nRDATE:20260120T090000Z"; got != want {
			t.Errorf("lenient=%v after RDate String() = %q, want %q", p.Lenient, got, want)
		}

		// An equal time written back keeps the period; a different instant
		// at that index is written as a date-time.
		c = s.Clone()
		rd := c.GetRDate()
		rd[0] = rd[0].Add(0)
		if got := c.String(); got != out {
			t.Errorf("lenient=%v equal time String() = %q, want %q", p.Lenient, got, out)
		}
		rd[1] = rd[1].Add(time.Hour)
		want := strings.Replace(out, "RDATE;VALUE=PERIOD:20260111T090000Z/20260111T100000Z", "RDATE:20260111T100000Z", 1)
		if got := c.String(); got != want {
			t.Errorf("lenient=%v changed time String() = %q, want %q", p.Lenient, got, want)
		}

		// SetRDates writes date-times.
		c = s.Clone()
		c.SetRDates(c.GetRDate())
		want = periodSetPrefix[:len(periodSetPrefix)-1] + "\nRDATE:20260110T090000Z\nRDATE:20260111T090000Z\nRDATE:20260112T090000Z"
		if got := c.String(); got != want {
			t.Errorf("lenient=%v after SetRDates String() = %q, want %q", p.Lenient, got, want)
		}
		// The original is unchanged.
		if got := s.String(); got != out {
			t.Errorf("lenient=%v original changed: %q", p.Lenient, got)
		}
	}
}

// TestParsedTimeSize checks that the period pointer did not grow parsedTime
// 112 bytes on 64-bit platforms, where it was measured.
func TestParsedTimeSize(t *testing.T) {
	size := unsafe.Sizeof(parsedTime{})
	if unsafe.Sizeof(uintptr(0)) != 8 {
		t.Logf("parsedTime is %d bytes on this platform", size)
		return
	}
	if size != 112 {
		t.Errorf("parsedTime is %d bytes, want 112", size)
	}
}

// TestPeriodAllocs checks that a PERIOD value costs at most one more
// allocation than the same start as a floating DATE-TIME RDATE.
func TestPeriodAllocs(t *testing.T) {
	const prefix = "DTSTART;TZID=America/New_York:20260101T090000\nRRULE:FREQ=DAILY;COUNT=1\n"
	cases := []struct {
		name             string
		values           int
		period, floating string
	}{
		{"one", 1,
			prefix + "RDATE;VALUE=PERIOD:20260110T090000/PT1H",
			prefix + "RDATE;VALUE=DATE-TIME:20260110T090000"},
		{"one-explicit-end", 1,
			prefix + "RDATE;VALUE=PERIOD:20260110T090000/20260110T100000",
			prefix + "RDATE;VALUE=DATE-TIME:20260110T090000"},
		{"one-no-value-param", 1,
			prefix + "RDATE;VALUE=PERIOD:20260110T090000/PT1H",
			prefix + "RDATE:20260110T090000"},
		{"three", 3,
			prefix + "RDATE;VALUE=PERIOD:20260110T090000/PT1H,20260111T090000/20260111T100000,20260112T090000/P1D",
			prefix + "RDATE;VALUE=DATE-TIME:20260110T090000,20260111T090000,20260112T090000"},
	}
	for _, c := range cases {
		measure := func(text string) float64 {
			if _, err := StrToRRuleSet(text); err != nil {
				t.Fatalf("%s: %v", c.name, err)
			}
			return testing.AllocsPerRun(200, func() {
				if _, err := StrToRRuleSet(text); err != nil {
					panic(err)
				}
			})
		}
		period, floating := measure(c.period), measure(c.floating)
		t.Logf("%s: PERIOD %.0f allocs, floating %.0f allocs", c.name, period, floating)
		if period-floating > float64(c.values) {
			t.Errorf("%s: PERIOD %.0f allocs, floating %.0f: more than %d extra", c.name, period, floating, c.values)
		}
	}
}
