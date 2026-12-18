package rrule

import (
	"errors"
	"testing"
	"time"
)

// Tests for RDATE, EXDATE and StrToDates values in a daylight-saving gap or
// fold (kentonium3/rrule-go#58). RFC 5545 section 3.3.5, with Erratum 4271:
// a nonexistent local time uses the UTC offset before the gap, and a
// repeated local time is its first occurrence, as DTSTART already does.

// transitionModes are the two parsing modes; the correction applies in both.
var transitionModes = []Parser{{}, {Lenient: true}}

// transitionAliases name loaded zones through a TZIDResolver, so the
// resolver output path (nominal digits written back) is covered too.
var transitionAliases = map[string]string{
	"America/New_York":    "Eastern Alias",
	"Europe/Berlin":       "Berlin Alias",
	"Australia/Lord_Howe": "Lord Howe Alias",
	"America/Santiago":    "Santiago Alias",
}

var transitionResolver = TZIDResolverFunc(func(name string) (*time.Location, error) {
	for zone, alias := range transitionAliases {
		if alias == name {
			return time.LoadLocation(zone)
		}
	}
	return nil, errors.New("not a known zone")
})

type transitionCase struct {
	name    string
	zone    string
	local   string // DATE-TIME digits as read
	want    string // the instant, RFC 3339 in UTC
	written string // digits a loaded zone writes back (from the instant)
	// preserve marks a row whose result is the same on v1.13.0.
	preserve bool
}

var transitionCases = []transitionCase{
	// T001: values in a gap or fold. The New York fold is a preservation
	// row: v1.13.0 already picks its first occurrence.
	{name: "new-york-gap", zone: "America/New_York", local: "20260308T023000", want: "2026-03-08T07:30:00Z", written: "20260308T033000"},
	{name: "berlin-fold", zone: "Europe/Berlin", local: "20261025T023000", want: "2026-10-25T00:30:00Z", written: "20261025T023000"},
	{name: "lord-howe-fold", zone: "Australia/Lord_Howe", local: "20260405T014500", want: "2026-04-04T14:45:00Z", written: "20260405T014500"},
	{name: "santiago-gap", zone: "America/Santiago", local: "20260906T003000", want: "2026-09-06T04:30:00Z", written: "20260906T013000"},
	{name: "new-york-fold", zone: "America/New_York", local: "20261101T013000", want: "2026-11-01T05:30:00Z", written: "20261101T013000", preserve: true},

	// T003: the same zones an hour away from each transition.
	{name: "new-york-before-gap", zone: "America/New_York", local: "20260308T013000", want: "2026-03-08T06:30:00Z", written: "20260308T013000", preserve: true},
	{name: "new-york-after-gap", zone: "America/New_York", local: "20260308T033000", want: "2026-03-08T07:30:00Z", written: "20260308T033000", preserve: true},
	{name: "new-york-after-fold", zone: "America/New_York", local: "20261101T023000", want: "2026-11-01T07:30:00Z", written: "20261101T023000", preserve: true},
	{name: "berlin-before-fold", zone: "Europe/Berlin", local: "20261025T013000", want: "2026-10-24T23:30:00Z", written: "20261025T013000", preserve: true},
	{name: "berlin-after-fold", zone: "Europe/Berlin", local: "20261025T033000", want: "2026-10-25T02:30:00Z", written: "20261025T033000", preserve: true},
	{name: "lord-howe-before-fold", zone: "Australia/Lord_Howe", local: "20260405T004500", want: "2026-04-04T13:45:00Z", written: "20260405T004500", preserve: true},
	{name: "lord-howe-after-fold", zone: "Australia/Lord_Howe", local: "20260405T024500", want: "2026-04-04T16:15:00Z", written: "20260405T024500", preserve: true},
	{name: "santiago-after-gap", zone: "America/Santiago", local: "20260906T013000", want: "2026-09-06T04:30:00Z", written: "20260906T013000", preserve: true},
}

func dayBefore(local string) string {
	t, err := time.Parse(LocalDateTimeFormat, local)
	if err != nil {
		panic(err)
	}
	return t.AddDate(0, 0, -1).Format(LocalDateTimeFormat)
}

func instantString(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// checkTransitionSet parses text, checks the printed lines, and checks that
// the printed text parses back to the same lines and occurrences.
func checkTransitionSet(t *testing.T, label string, p Parser, text, wantText string) *Set {
	t.Helper()
	s, err := p.RRuleSet(text)
	if err != nil {
		t.Errorf("%s lenient=%v RRuleSet(%q): %v", label, p.Lenient, text, err)
		return nil
	}
	got := s.String()
	if got != wantText {
		t.Errorf("%s lenient=%v String():\n got %q\nwant %q", label, p.Lenient, got, wantText)
	}
	again, err := p.RRuleSet(got)
	if err != nil {
		t.Errorf("%s lenient=%v reparse(%q): %v", label, p.Lenient, got, err)
		return s
	}
	if again.String() != got || !sameInstants(again.All(), s.All()) ||
		!sameInstants(again.GetRDate(), s.GetRDate()) || !sameInstants(again.GetExDate(), s.GetExDate()) {
		t.Errorf("%s lenient=%v round trip of %q changed: %q", label, p.Lenient, got, again.String())
	}
	return s
}

func TestRDateEXDateTransitions(t *testing.T) {
	for _, c := range transitionCases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			loc, err := time.LoadLocation(c.zone)
			if err != nil {
				t.Fatal(err)
			}
			alias := transitionAliases[c.zone]
			for _, p := range transitionModes {
				// RDATE with a TZID, in a set whose UTC DTSTART is far from the
				// transition.
				text := "DTSTART:20260101T120000Z\nRDATE;TZID=" + c.zone + ":" + c.local
				if s := checkTransitionSet(t, "rdate-tzid", p, text,
					"DTSTART:20260101T120000Z\nRDATE;TZID="+c.zone+":"+c.written); s != nil {
					if got := instantString(s.GetRDate()[0]); got != c.want {
						t.Errorf("rdate-tzid lenient=%v: got %s, want %s", p.Lenient, got, c.want)
					}
				}

				// A floating RDATE inherits the DTSTART's zone.
				text = "DTSTART;TZID=" + c.zone + ":20260115T120000\nRDATE:" + c.local
				if s := checkTransitionSet(t, "rdate-floating", p, text,
					"DTSTART;TZID="+c.zone+":20260115T120000\nRDATE;TZID="+c.zone+":"+c.written); s != nil {
					if got := instantString(s.GetRDate()[0]); got != c.want {
						t.Errorf("rdate-floating lenient=%v: got %s, want %s", p.Lenient, got, c.want)
					}
				}

				// EXDATE with a TZID removes the occurrence a DAILY series
				// generates at that local time on the transition day.
				start := dayBefore(c.local)
				text = "DTSTART;TZID=" + c.zone + ":" + start + "\nRRULE:FREQ=DAILY;COUNT=3\nEXDATE;TZID=" + c.zone + ":" + c.local
				if s := checkTransitionSet(t, "exdate-tzid", p, text,
					"DTSTART;TZID="+c.zone+":"+start+"\nRRULE:FREQ=DAILY;COUNT=3\nEXDATE;TZID="+c.zone+":"+c.written); s != nil {
					all := s.All()
					if len(all) != 2 {
						t.Errorf("exdate-tzid lenient=%v: got %d occurrences %v, want 2", p.Lenient, len(all), all)
					}
					for _, v := range all {
						if instantString(v) == c.want {
							t.Errorf("exdate-tzid lenient=%v: occurrence %s survived its EXDATE", p.Lenient, c.want)
						}
					}
				}

				// An RDATE equal to the DTSTART is one occurrence.
				text = "DTSTART;TZID=" + c.zone + ":" + c.local + "\nRRULE:FREQ=DAILY;COUNT=2\nRDATE;TZID=" + c.zone + ":" + c.local
				if s, err := p.RRuleSet(text); err != nil {
					t.Errorf("duplicate lenient=%v: %v", p.Lenient, err)
				} else if all := s.All(); len(all) != 2 || instantString(all[0]) != c.want {
					t.Errorf("duplicate lenient=%v: got %v, want 2 occurrences starting %s", p.Lenient, all, c.want)
				}

				// The resolver path writes the nominal digits as read, and both
				// a TZID value and a floating value inheriting a resolved
				// DTSTART read back to the same instant.
				rp := p
				rp.Resolver = transitionResolver
				text = "DTSTART:20260101T120000Z\nRDATE;TZID=" + alias + ":" + c.local
				if s := checkTransitionSet(t, "rdate-resolver", rp, text,
					"DTSTART:20260101T120000Z\nRDATE;TZID="+alias+":"+c.local); s != nil {
					if got := instantString(s.GetRDate()[0]); got != c.want {
						t.Errorf("rdate-resolver lenient=%v: got %s, want %s", p.Lenient, got, c.want)
					}
				}
				text = "DTSTART;TZID=" + alias + ":20260115T120000\nRDATE:" + c.local
				if s := checkTransitionSet(t, "rdate-resolver-floating", rp, text,
					"DTSTART;TZID="+alias+":20260115T120000\nRDATE;TZID="+alias+":"+c.local); s != nil {
					if got := instantString(s.GetRDate()[0]); got != c.want {
						t.Errorf("rdate-resolver-floating lenient=%v: got %s, want %s", p.Lenient, got, c.want)
					}
				}
			}

			// StrToDates and StrToDatesInLoc take no Parser.
			ts, err := StrToDates("TZID=" + c.zone + ":" + c.local)
			if err != nil || len(ts) != 1 || instantString(ts[0]) != c.want {
				t.Errorf("StrToDates: got %v, %v; want %s", ts, err, c.want)
			}
			ts, err = StrToDatesInLoc(c.local, loc)
			if err != nil || len(ts) != 1 || instantString(ts[0]) != c.want || ts[0].Location() != loc {
				t.Errorf("StrToDatesInLoc: got %v, %v; want %s in %s", ts, err, c.want, c.zone)
			}
		})
	}
}

// TestRDateEXDateTransitionsUnchangedForms pins UTC and DATE values on
// transition days to their v1.13.0 results. They do not take the
// DATE-TIME correction.
func TestRDateEXDateTransitionsUnchangedForms(t *testing.T) {
	santiago, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range transitionModes {
		// UTC values on transition days.
		for _, v := range []string{"20260308T023000Z", "20261025T003000Z", "20260404T144500Z"} {
			s := checkTransitionSet(t, "rdate-utc", p, "DTSTART:20260101T120000Z\nRDATE:"+v,
				"DTSTART:20260101T120000Z\nRDATE:"+v)
			want := v[:4] + "-" + v[4:6] + "-" + v[6:8] + "T" + v[9:11] + ":" + v[11:13] + ":" + v[13:15] + "Z"
			if s != nil && instantString(s.GetRDate()[0]) != want {
				t.Errorf("rdate-utc lenient=%v %s: got %s", p.Lenient, v, instantString(s.GetRDate()[0]))
			}
		}
		s := checkTransitionSet(t, "exdate-utc", p,
			"DTSTART;TZID=America/New_York:20260307T033000\nRRULE:FREQ=DAILY;COUNT=3\nEXDATE:20260308T073000Z",
			"DTSTART;TZID=America/New_York:20260307T033000\nRRULE:FREQ=DAILY;COUNT=3\nEXDATE:20260308T073000Z")
		if s != nil && len(s.All()) != 2 {
			t.Errorf("exdate-utc lenient=%v: got %v", p.Lenient, s.All())
		}

		// A DATE RDATE on a day whose midnight is in a gap keeps its v1.13.0
		// instant and text: America/Santiago skips 00:00 to 01:00 on
		// 2026-09-06. With a TZID it is written, as before, as the local time
		// of its instant, which is not on a transition day and reads back the
		// same.
		s = checkTransitionSet(t, "rdate-date-santiago", p,
			"DTSTART;TZID=America/Santiago:20260901T090000\nRDATE;VALUE=DATE:20260906",
			"DTSTART;TZID=America/Santiago:20260901T090000\nRDATE;VALUE=DATE:20260906")
		if s != nil {
			if got := instantString(s.GetRDate()[0]); got != "2026-09-06T03:00:00Z" {
				t.Errorf("rdate-date-santiago lenient=%v: got %s, want 2026-09-06T03:00:00Z", p.Lenient, got)
			}
		}
		s = checkTransitionSet(t, "rdate-date-tzid-santiago", p,
			"DTSTART:20260101T120000Z\nRDATE;VALUE=DATE;TZID=America/Santiago:20260906",
			"DTSTART:20260101T120000Z\nRDATE;TZID=America/Santiago:20260905T230000")
		if s != nil {
			if got := instantString(s.GetRDate()[0]); got != "2026-09-06T03:00:00Z" {
				t.Errorf("rdate-date-tzid-santiago lenient=%v: got %s, want 2026-09-06T03:00:00Z", p.Lenient, got)
			}
		}
	}

	// StrToDates with UTC and DATE values.
	for _, c := range []struct {
		in   string
		loc  *time.Location
		want string
	}{
		{"20260308T023000Z", time.UTC, "2026-03-08T02:30:00Z"},
		{"20260308T023000Z", santiago, "2026-03-08T02:30:00Z"},
		{"20260308", time.UTC, "2026-03-08T00:00:00Z"},
		{"20260906", santiago, "2026-09-06T03:00:00Z"},
		{"TZID=America/Santiago:20260906", time.UTC, "2026-09-06T03:00:00Z"},
		{"VALUE=DATE;TZID=America/New_York:20260308", time.UTC, "2026-03-08T05:00:00Z"},
	} {
		ts, err := StrToDatesInLoc(c.in, c.loc)
		if err != nil || len(ts) != 1 || instantString(ts[0]) != c.want {
			t.Errorf("StrToDatesInLoc(%q, %s): got %v, %v; want %s", c.in, c.loc, ts, err, c.want)
		}
	}
}
