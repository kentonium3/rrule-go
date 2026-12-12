package rrule

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// RFC 5545 names and enumerated values are case-insensitive for ASCII letters
// only (RFC 5234 section 2.3). U+0131 and U+017F, the two non-ASCII runes Go
// upper-cases to ASCII letters, must not turn text into a keyword. Such text
// behaves as any other unrecognised name or value.
func TestASCIIFoldOnly(t *testing.T) {
	rules := []struct{ in, err string }{
		{"FREQ=DAıLY;COUNT=2", "undefined frequency: DAıLY"},
		{"FREQ=WEEKLY;BYDAY=ſU;COUNT=2", "undefined weekday: ſU"},
		{"FREQ=WEEKLY;WKST=ſU;COUNT=2", "undefined weekday: ſU"},
		{"FREQ=DAILY;UNTıL=20270105T000000Z", "unknown RRULE property: UNTıL"},
		{"FREQ=DAILY;COUNT=2;DTſTART=20270101T090000Z", "unknown RRULE property: DTſTART"},
		{"FREQ=é", "undefined frequency: é"},
		// ASCII lower case keeps v1.12.0's reading and texts.
		{"freq=bogus", "undefined frequency: BOGUS"},
	}
	for _, p := range []Parser{{}, {Lenient: true}} {
		for _, c := range rules {
			for name, parse := range map[string]func(string) error{
				"ROption": func(s string) error { _, err := p.ROption(s, time.UTC); return err },
				"RRule":   func(s string) error { _, err := p.RRule(s); return err },
				"RRuleSet": func(s string) error {
					_, err := p.RRuleSet("DTSTART:20270101T090000Z\nRRULE:" + s)
					return err
				},
			} {
				err := parse(c.in)
				if err == nil || !strings.HasSuffix(err.Error(), c.err) {
					t.Errorf("lenient=%v %s(%q) error = %v, want suffix %q", p.Lenient, name, c.in, err, c.err)
				}
			}
		}
		if r, err := p.RRule("freq=weekly;byday=su;wkst=mo;count=1;dtstart=20270101T090000Z"); err != nil {
			t.Errorf("lenient=%v: ASCII lower case: %v", p.Lenient, err)
		} else if got := r.OrigOptions.RRuleString(); got != "FREQ=WEEKLY;COUNT=1;BYDAY=SU" {
			t.Errorf("lenient=%v: ASCII lower case read as %q", p.Lenient, got)
		}

		// An unknown parameter is ignored: TZıD is not TZID.
		s, err := p.RRuleSet("DTSTART;TZıD=America/New_York:20270101T090000\nRRULE:FREQ=DAILY;COUNT=1")
		if err != nil {
			t.Fatalf("lenient=%v: %v", p.Lenient, err)
		}
		if got := s.All(); len(got) != 1 || !got[0].Equal(time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)) {
			t.Errorf("lenient=%v: TZıD read as a TZID: %v", p.Lenient, got)
		}
		// VALUE=DATE-TıME is not DATE-TIME.
		for _, c := range []struct{ in, err string }{
			{"DTSTART;VALUE=DATE-TıME:20270101T090000Z\nRRULE:FREQ=DAILY;COUNT=1", "DTSTART: unsupported VALUE=DATE-TıME"},
			{"DTSTART:20270101T090000Z\nRRULE:FREQ=DAILY;COUNT=1\nRDATE;VALUE=DATE-TıME:20270110T090000Z", "RDATE: unsupported VALUE=DATE-TıME"},
		} {
			if _, err := p.RRuleSet(c.in); err == nil || err.Error() != c.err {
				t.Errorf("lenient=%v: RRuleSet(%q) error = %v, want %q", p.Lenient, c.in, err, c.err)
			}
		}
		// DTſTART is an unknown property, which set text ignores.
		s, err = p.RRuleSet("DTSTART:20270101T090000Z\nRRULE:FREQ=DAILY;COUNT=1\nDTſTART:garbage")
		if err != nil || len(s.All()) != 1 {
			t.Errorf("lenient=%v: unknown property DTſTART: %v", p.Lenient, err)
		}
	}
	if s := asciiUpper("aıſz-é"); s != "AıſZ-é" {
		t.Errorf("asciiUpper = %q", s)
	}
	if s := "NO-LOWER"; asciiUpper(s) != s {
		t.Errorf("asciiUpper changed %q", s)
	}
}

// An RRULE content line needs a colon before its value (RFC 5545 section
// 3.1). Single-rule text without one fails as in v1.11.1; default set
// parsing reports it as non-conforming; Lenient sets read it as v1.11.1 did.
func TestRRuleWithoutColon(t *testing.T) {
	single := []string{
		"RRULE;FREQ=DAILY;COUNT=2",
		"RRULE;X-A=1;FREQ=DAILY;COUNT=2",
		"DTSTART:20270101T090000Z\nRRULE;FREQ=DAILY;COUNT=2",
		"RRULE;X-A=\"a:b\";FREQ=DAILY",
	}
	for _, p := range []Parser{{}, {Lenient: true}} {
		for _, in := range single {
			if _, err := p.ROption(in, time.UTC); err == nil || err.Error() != "wrong format" {
				t.Errorf("lenient=%v ROption(%q) error = %v, want wrong format", p.Lenient, in, err)
			}
			if _, err := p.RRule(in); err == nil || err.Error() != "wrong format" {
				t.Errorf("lenient=%v RRule(%q) error = %v, want wrong format", p.Lenient, in, err)
			}
		}
		// A colon after quoted parameters is the separator.
		if _, err := p.RRule("RRULE;X-A=\"a:b\":FREQ=DAILY;COUNT=1"); err != nil {
			t.Errorf("lenient=%v: quoted parameter then colon: %v", p.Lenient, err)
		}
		// Quote errors keep precedence.
		if _, err := p.RRule("RRULE;X-A=\"a:FREQ=DAILY"); err == nil || err.Error() != "RRULE: unterminated quoted parameter value" {
			t.Errorf("lenient=%v: unterminated quote: %v", p.Lenient, err)
		}
	}
	if _, err := StrToRRule("RRULE;FREQ=DAILY;COUNT=2"); err == nil || err.Error() != "wrong format" {
		t.Errorf("StrToRRule: %v", err)
	}
	if _, err := StrToROption("RRULE;FREQ=DAILY;COUNT=2"); err == nil || err.Error() != "wrong format" {
		t.Errorf("StrToROption: %v", err)
	}

	const set = "DTSTART:20270101T090000Z\nRRULE;FREQ=DAILY;COUNT=2"
	const want = `invalid RRULE line "RRULE;FREQ=DAILY;COUNT=2": RRULE has no ':' before its value (RFC 5545 section 3.1)`
	for name, parse := range map[string]func() error{
		"StrToRRuleSet":      func() error { _, err := StrToRRuleSet(set); return err },
		"StrSliceToRRuleSet": func() error { _, err := StrSliceToRRuleSet(strings.Split(set, "\n")); return err },
		"Parser.RRuleSet":    func() error { _, err := Parser{}.RRuleSet(set); return err },
		"RRuleSetFromLines": func() error {
			_, err := Parser{}.RRuleSetFromLines(strings.Split(set, "\n"), time.UTC)
			return err
		},
	} {
		err := parse()
		if err == nil || err.Error() != want || !errors.Is(err, ErrNonConformingRule) {
			t.Errorf("%s: error = %v, want %q wrapping ErrNonConformingRule", name, err, want)
		}
	}
	lenient := Parser{Lenient: true}
	s, err := lenient.RRuleSet(set)
	if err != nil || len(s.All()) != 2 {
		t.Errorf("lenient set: %v", err)
	}
	if _, err := lenient.RRuleSetFromLines(strings.Split(set, "\n"), time.UTC); err != nil {
		t.Errorf("lenient set from lines: %v", err)
	}
	// Text the legacy reading rejects keeps its error, in both modes.
	for _, p := range []Parser{{}, lenient} {
		for _, in := range []string{"RRULE;X-A=1", "RRULE;X-A=1;FREQ=DAILY"} {
			_, err := p.RRuleSet("DTSTART:20270101T090000Z\n" + in)
			want := `invalid RRULE line "` + in + `": unknown RRULE property: X-A`
			if err == nil || err.Error() != want || errors.Is(err, ErrNonConformingRule) {
				t.Errorf("lenient=%v %q: error = %v, want %q", p.Lenient, in, err, want)
			}
		}
		if _, err := p.RRuleSet("DTSTART:20270101T090000Z\nRRULE;X-A=\"a:FREQ=DAILY"); err == nil || err.Error() != "RRULE: unterminated quoted parameter value" {
			t.Errorf("lenient=%v: set unterminated quote: %v", p.Lenient, err)
		}
	}
	// An RRULE value that is itself RRULE text without a colon fails as in
	// v1.11.1, in both modes and both set functions.
	for _, p := range []Parser{{}, lenient} {
		const in = "DTSTART:20270101T090000Z\nRRULE:RRULE;FREQ=DAILY;COUNT=2"
		const want = `invalid RRULE line "RRULE:RRULE;FREQ=DAILY;COUNT=2": wrong format`
		if _, err := p.RRuleSet(in); err == nil || err.Error() != want {
			t.Errorf("lenient=%v nested RRULE: %v", p.Lenient, err)
		}
		if _, err := p.RRuleSetFromLines(strings.Split(in, "\n"), time.UTC); err == nil || err.Error() != want {
			t.Errorf("lenient=%v nested RRULE from lines: %v", p.Lenient, err)
		}
	}
	// EXRULE stays ignored, with its legacy reading.
	for _, p := range []Parser{{}, lenient} {
		if _, err := p.RRuleSet("DTSTART:20270101T090000Z\nRRULE:FREQ=DAILY;COUNT=1\nEXRULE;FREQ=DAILY"); err != nil {
			t.Errorf("lenient=%v EXRULE without colon: %v", p.Lenient, err)
		}
	}
}
