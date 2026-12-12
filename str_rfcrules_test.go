package rrule

import (
	"strings"
	"testing"
	"time"
)

// Tests for RFC 5545 section 3.3.10 rules this release follows: BYHOUR,
// BYMINUTE and BYSECOND are ignored when DTSTART is a DATE,
// and BYSECOND=60 is a valid leap second that never occurs.

var rfcModes = []Parser{{}, {Lenient: true}}

// rfcOcc gives up to n occurrences, each in its own location.
func rfcOcc(next Next, n int) string {
	var occ []string
	for i := 0; i < n; i++ {
		t, ok := next()
		if !ok {
			break
		}
		occ = append(occ, t.Format(time.RFC3339))
	}
	return strings.Join(occ, ",")
}

const dateStart = "DTSTART;VALUE=DATE:20260101"

func TestRFCStory4(t *testing.T) {
	for _, p := range rfcModes {
		r, err := p.RRule(dateStart + "\nRRULE:FREQ=DAILY;COUNT=2;BYHOUR=9")
		if err != nil {
			t.Fatalf("lenient=%v scenario 1/2: %v", p.Lenient, err)
		}
		if got, want := rfcOcc(r.Iterator(), 5), "2026-01-01T00:00:00Z,2026-01-02T00:00:00Z"; got != want {
			t.Errorf("lenient=%v scenario 1/2: %s, want %s", p.Lenient, got, want)
		}
		start := "DTSTART:20260101T000000Z\nRRULE:"
		r0, err := p.RRule(start + "FREQ=MINUTELY;COUNT=2;BYSECOND=0")
		if err != nil {
			t.Fatal(err)
		}
		r060, err := p.RRule(start + "FREQ=MINUTELY;COUNT=2;BYSECOND=0,60")
		if err != nil {
			t.Fatalf("lenient=%v scenario 3: %v", p.Lenient, err)
		}
		if got, want := rfcOcc(r060.Iterator(), 5), rfcOcc(r0.Iterator(), 5); got != want || want == "" {
			t.Errorf("lenient=%v scenario 3: %s, want %s", p.Lenient, got, want)
		}
		r60, err := p.RRule(start + "FREQ=MINUTELY;COUNT=2;BYSECOND=60")
		if err != nil {
			t.Fatalf("lenient=%v scenario 4: %v", p.Lenient, err)
		}
		if got := rfcOcc(r60.Iterator(), 5); got != "" {
			t.Errorf("lenient=%v scenario 4: %s, want none", p.Lenient, got)
		}
	}
}

// dateStartForms gives the rule text with its DATE DTSTART inline, on its own
// line, and shared by a set.
func dateStartForms(t *testing.T, p Parser, rule string) map[string]Next {
	t.Helper()
	forms := map[string]Next{}
	inline, err := p.RRule("DTSTART=20260101;" + rule)
	if err != nil {
		t.Fatalf("inline %q: %v", rule, err)
	}
	forms["inline"] = inline.Iterator()
	line, err := p.RRule(dateStart + "\nRRULE:" + rule)
	if err != nil {
		t.Fatalf("line %q: %v", rule, err)
	}
	forms["line"] = line.Iterator()
	set, err := p.RRuleSet(dateStart + "\nRRULE:" + rule)
	if err != nil {
		t.Fatalf("set %q: %v", rule, err)
	}
	forms["set"] = set.Iterator()
	return forms
}

func TestRFCDateStartIgnoresTimeParts(t *testing.T) {
	for _, c := range []struct{ rule, want string }{
		{"FREQ=DAILY;COUNT=3;BYHOUR=9,10", "2026-01-01T00:00:00Z,2026-01-02T00:00:00Z,2026-01-03T00:00:00Z"},
		{"FREQ=DAILY;COUNT=2;BYMINUTE=30", "2026-01-01T00:00:00Z,2026-01-02T00:00:00Z"},
		{"FREQ=DAILY;COUNT=2;BYSECOND=15", "2026-01-01T00:00:00Z,2026-01-02T00:00:00Z"},
		{"FREQ=WEEKLY;COUNT=2;BYHOUR=9;BYMINUTE=15;BYSECOND=5", "2026-01-01T00:00:00Z,2026-01-08T00:00:00Z"},
		{"FREQ=MONTHLY;COUNT=2;BYHOUR=9", "2026-01-01T00:00:00Z,2026-02-01T00:00:00Z"},
		{"FREQ=YEARLY;COUNT=2;BYMINUTE=0,30", "2026-01-01T00:00:00Z,2027-01-01T00:00:00Z"},
		{"FREQ=HOURLY;COUNT=3;BYHOUR=9", "2026-01-01T00:00:00Z,2026-01-01T01:00:00Z,2026-01-01T02:00:00Z"},
		{"FREQ=MINUTELY;COUNT=2;BYMINUTE=30;BYSECOND=10", "2026-01-01T00:00:00Z,2026-01-01T00:01:00Z"},
		{"FREQ=SECONDLY;COUNT=2;BYSECOND=30", "2026-01-01T00:00:00Z,2026-01-01T00:00:01Z"},
		{"FREQ=DAILY;COUNT=2;BYSETPOS=1;BYHOUR=9", "2026-01-01T00:00:00Z,2026-01-02T00:00:00Z"},
		{"FREQ=DAILY;COUNT=2;BYSETPOS=-1;BYHOUR=9,17;BYMINUTE=0,30", "2026-01-01T00:00:00Z,2026-01-02T00:00:00Z"},
		{"FREQ=HOURLY;COUNT=2;BYSETPOS=1;BYMINUTE=30", "2026-01-01T00:00:00Z,2026-01-01T01:00:00Z"},
		// The remaining set has one member, so position 2 selects nothing.
		{"FREQ=DAILY;BYSETPOS=2;BYHOUR=9,10;UNTIL=20260103", ""},
		// Precedence: BYSECOND is ignored whole, 60 included.
		{"FREQ=DAILY;COUNT=2;BYSECOND=60", "2026-01-01T00:00:00Z,2026-01-02T00:00:00Z"},
	} {
		for _, p := range rfcModes {
			for form, next := range dateStartForms(t, p, c.rule) {
				if got := rfcOcc(next, 5); got != c.want {
					t.Errorf("lenient=%v %s %q:\n got %s\nwant %s", p.Lenient, form, c.rule, got, c.want)
				}
			}
		}
	}
}

func TestRFCDateTimeStartKeepsTimeParts(t *testing.T) {
	for _, p := range rfcModes {
		r, err := p.RRule("DTSTART:20260101T000000Z\nRRULE:FREQ=DAILY;COUNT=2;BYHOUR=9")
		if err != nil {
			t.Fatal(err)
		}
		if got, want := rfcOcc(r.Iterator(), 5), "2026-01-01T09:00:00Z,2026-01-02T09:00:00Z"; got != want {
			t.Errorf("lenient=%v: %s, want %s", p.Lenient, got, want)
		}
	}
}

func TestRFCDateStartSurfacesUnchanged(t *testing.T) {
	text := dateStart + "\nRRULE:FREQ=DAILY;COUNT=2;BYSETPOS=1;BYHOUR=9"
	for _, p := range rfcModes {
		opt, err := p.ROption(text, time.UTC)
		if err != nil {
			t.Fatal(err)
		}
		if len(opt.Byhour) != 1 || opt.Byhour[0] != 9 || len(opt.Bysetpos) != 1 {
			t.Errorf("lenient=%v ROption lost parts: %+v", p.Lenient, opt)
		}
		r, err := p.RRule(text)
		if err != nil {
			t.Fatal(err)
		}
		want := "DTSTART;VALUE=DATE:20260101\nRRULE:FREQ=DAILY;COUNT=2;BYSETPOS=1;BYHOUR=9"
		if got := r.String(); got != want {
			t.Errorf("lenient=%v String:\n got %q\nwant %q", p.Lenient, got, want)
		}
		again, err := Parser{}.RRule(r.String())
		if err != nil {
			t.Fatalf("lenient=%v strict reparse: %v", p.Lenient, err)
		}
		if got, want := rfcOcc(again.Iterator(), 5), rfcOcc(r.Iterator(), 5); got != want {
			t.Errorf("lenient=%v reparse: %s, want %s", p.Lenient, got, want)
		}
	}
	// Lenient ROption accepts an out-of-range value; NewRRule still rejects it.
	opt, err := Parser{Lenient: true}.ROption(dateStart+"\nRRULE:FREQ=DAILY;BYHOUR=25", time.UTC)
	if err != nil {
		t.Fatalf("lenient ROption BYHOUR=25: %v", err)
	}
	if _, err := NewRRule(*opt); errText(err) != "byhour must be between 0 and 23" {
		t.Errorf("NewRRule BYHOUR=25: %v", err)
	}
}

func TestRFCLeapSecond(t *testing.T) {
	start := "DTSTART:20260101T000000Z\nRRULE:"
	for _, freq := range []string{"YEARLY", "MONTHLY", "WEEKLY", "DAILY", "HOURLY", "MINUTELY", "SECONDLY"} {
		for _, end := range []string{";COUNT=2", ";UNTIL=20280101T000000Z", ""} {
			rule := "FREQ=" + freq + end + ";BYSECOND=60"
			for _, p := range rfcModes {
				r, err := p.RRule(start + rule)
				if err != nil {
					t.Errorf("lenient=%v %s: %v", p.Lenient, rule, err)
					continue
				}
				if got := r.All(); len(got) != 0 {
					t.Errorf("lenient=%v %s: %v, want none", p.Lenient, rule, got)
				}
				if !strings.Contains(r.String(), "BYSECOND=60") {
					t.Errorf("lenient=%v %s String lost 60: %s", p.Lenient, rule, r.String())
				}
				set, err := p.RRuleSet(start + rule + "\nRDATE:20260105T000000Z")
				if err != nil {
					t.Fatal(err)
				}
				if got := rfcOcc(set.Iterator(), 5); got != "2026-01-05T00:00:00Z" {
					t.Errorf("lenient=%v %s set: %s", p.Lenient, rule, got)
				}
			}
		}
	}
	dt := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	r, err := NewRRule(ROption{Freq: MINUTELY, Dtstart: dt, Bysecond: []int{60}})
	if err != nil {
		t.Fatalf("NewRRule BYSECOND 60: %v", err)
	}
	if got := r.All(); len(got) != 0 || r.OrigOptions.Bysecond[0] != 60 {
		t.Errorf("code-built 60: %v, OrigOptions %v", got, r.OrigOptions.Bysecond)
	}
	if got := r.Between(dt, dt.AddDate(1, 0, 0), true); len(got) != 0 {
		t.Errorf("Between: %v", got)
	}
	if got := r.After(dt, true); !got.IsZero() {
		t.Errorf("After: %v", got)
	}
	if got := r.Before(dt.AddDate(1, 0, 0), true); !got.IsZero() {
		t.Errorf("Before: %v", got)
	}
	r, err = NewRRule(ROption{Freq: MINUTELY, Dtstart: dt, Count: 2, Bysecond: []int{0, 60, 60}})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := rfcOcc(r.Iterator(), 5), "2026-01-01T00:00:00Z,2026-01-01T00:01:00Z"; got != want {
		t.Errorf("code-built 0,60: %s, want %s", got, want)
	}
	for _, p := range rfcModes {
		if _, err := p.RRule(start + "FREQ=MINUTELY;BYSECOND=61"); errText(err) != "bysecond must be between 0 and 59" {
			t.Errorf("lenient=%v BYSECOND=61: %v", p.Lenient, err)
		}
	}
	if _, err := NewRRule(ROption{Freq: MINUTELY, Dtstart: dt, Bysecond: []int{61}}); errText(err) != "bysecond must be between 0 and 59" {
		t.Errorf("NewRRule BYSECOND 61: %v", err)
	}
}

// TestRFCRebuilds checks that every path that rebuilds a rule recomputes the
// DATE-start and leap-second state.
func TestRFCRebuilds(t *testing.T) {
	midnight := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	dates := "2026-01-01T00:00:00Z,2026-01-02T00:00:00Z"
	nine := "2026-01-01T09:00:00Z,2026-01-02T09:00:00Z"
	for _, p := range rfcModes {
		// A set's DATE start reaches a rule with no DTSTART of its own.
		r, err := p.RRule("FREQ=DAILY;COUNT=2;BYHOUR=9")
		if err != nil {
			t.Fatal(err)
		}
		set, err := p.RRuleSet(dateStart + "\nRDATE;VALUE=DATE:20260101")
		if err != nil {
			t.Fatal(err)
		}
		set.RRule(r)
		if got := rfcOcc(set.Iterator(), 5); got != dates {
			t.Errorf("lenient=%v Set.RRule: %s, want %s", p.Lenient, got, dates)
		}
		// A public Set.DTStart replaces the parsed start, so BYHOUR applies.
		set.DTStart(midnight)
		if got := rfcOcc(set.Iterator(), 5); got != "2026-01-01T00:00:00Z,"+nine {
			t.Errorf("lenient=%v Set.DTStart: %s", p.Lenient, got)
		}

		parsed, err := p.RRule(dateStart + "\nRRULE:FREQ=DAILY;COUNT=2;BYHOUR=9")
		if err != nil {
			t.Fatal(err)
		}
		// ROption copied from a parse keeps its metadata.
		copied, err := NewRRule(parsed.OrigOptions)
		if err != nil {
			t.Fatal(err)
		}
		if got := rfcOcc(copied.Iterator(), 5); got != dates {
			t.Errorf("lenient=%v copied ROption: %s", p.Lenient, got)
		}
		// UNTIL rebuilds keep the parsed start.
		untilRule, err := p.RRule(dateStart + "\nRRULE:FREQ=DAILY;BYHOUR=9;BYSECOND=60")
		if err != nil {
			t.Fatal(err)
		}
		untilRule.Until(time.Date(2026, 1, 2, 23, 0, 0, 0, time.UTC))
		if got := rfcOcc(untilRule.Iterator(), 5); got != dates {
			t.Errorf("lenient=%v Until rebuild: %s", p.Lenient, got)
		}
		// A public DTStart replaces the parsed start: BYHOUR applies again,
		// and the 60-only BYSECOND then leaves no occurrences.
		parsed.DTStart(midnight)
		if got := rfcOcc(parsed.Iterator(), 5); got != nine {
			t.Errorf("lenient=%v RRule.DTStart: %s, want %s", p.Lenient, got, nine)
		}
		untilRule.DTStart(midnight)
		if got := rfcOcc(untilRule.Iterator(), 5); got != "" {
			t.Errorf("lenient=%v DTStart with 60: %s, want none", p.Lenient, got)
		}
		// And back: a leap-second-only rule given a DATE start by a set.
		leap, err := p.RRule("FREQ=DAILY;COUNT=2;BYSECOND=60")
		if err != nil {
			t.Fatal(err)
		}
		if got := rfcOcc(leap.Iterator(), 5); got != "" {
			t.Errorf("lenient=%v leap alone: %s", p.Lenient, got)
		}
		set2, err := p.RRuleSet(dateStart + "\nRDATE;VALUE=DATE:20260101")
		if err != nil {
			t.Fatal(err)
		}
		set2.RRule(leap)
		if got := rfcOcc(set2.Iterator(), 5); got != dates {
			t.Errorf("lenient=%v leap given DATE start: %s, want %s", p.Lenient, got, dates)
		}
	}
	// Options built in code carry no DATE form: the parts apply.
	r, err := NewRRule(ROption{Freq: DAILY, Dtstart: midnight, Count: 2, Byhour: []int{9}})
	if err != nil {
		t.Fatal(err)
	}
	if got := rfcOcc(r.Iterator(), 5); got != nine {
		t.Errorf("code-built: %s, want %s", got, nine)
	}
}
