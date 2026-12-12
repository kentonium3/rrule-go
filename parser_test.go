// 2017-2022, Teambition. All rights reserved.

package rrule

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

// errText gives an error's text, or "" for nil, for comparing results.
func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// setOccurrences gives a set's first 16 occurrences in UTC (RFC 3339).
func setOccurrences(s *Set) string {
	next := s.Iterator()
	var occ []string
	for i := 0; i < 16; i++ {
		t, ok := next()
		if !ok {
			break
		}
		occ = append(occ, t.UTC().Format(time.RFC3339))
	}
	return strings.Join(occ, ",")
}

var equivalenceInputs = []string{
	"FREQ=DAILY;COUNT=3",
	"DTSTART:20270101T000000Z\nRRULE:FREQ=WEEKLY;BYDAY=MO,FR;COUNT=4",
	"DTSTART;TZID=America/New_York:20270101T090000\nRRULE:FREQ=DAILY;UNTIL=20270105T140000Z",
	"DTSTART:20270101T000000Z\nRRULE:FREQ=WEEKLY;BYMONTHDAY=5",
	"FREQ=DAILY;COUNT=0",
	"FREQ=YEARLY;BYMONTH=13",
	"FREQ=DAILY;FOO=1",
	"freq=daily",
	"",
}

// TestParserZeroValueEqualsExistingFunctions checks the contract's six
// equivalences over valid, forbidden and invalid input.
func TestParserZeroValueEqualsExistingFunctions(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	for _, in := range equivalenceInputs {
		o1, e1 := StrToROption(in)
		o2, e2 := Parser{}.ROption(in, time.UTC)
		if errText(e1) != errText(e2) || e1 == nil && o1.String() != o2.String() {
			t.Errorf("StrToROption(%q) != Parser{}.ROption(UTC): %v / %v", in, e1, e2)
		}
		o1, e1 = StrToROptionInLocation(in, ny)
		o2, e2 = Parser{}.ROption(in, ny)
		if errText(e1) != errText(e2) || e1 == nil && o1.String() != o2.String() {
			t.Errorf("StrToROptionInLocation(%q) != Parser{}.ROption: %v / %v", in, e1, e2)
		}
		r1, e1 := StrToRRule(in)
		r2, e2 := Parser{}.RRule(in)
		if errText(e1) != errText(e2) || e1 == nil && (r1.String() != r2.String() || occurrencesString(r1) != occurrencesString(r2)) {
			t.Errorf("StrToRRule(%q) != Parser{}.RRule: %v / %v", in, e1, e2)
		}
		set := "DTSTART:20270101T000000Z\nRRULE:" + strings.TrimPrefix(in, "DTSTART:20270101T000000Z\nRRULE:")
		if strings.Contains(in, "TZID") {
			set = in
		}
		s1, e1 := StrToRRuleSet(set)
		s2, e2 := Parser{}.RRuleSet(set)
		if errText(e1) != errText(e2) || e1 == nil && (s1.String() != s2.String() || setOccurrences(s1) != setOccurrences(s2)) {
			t.Errorf("StrToRRuleSet(%q) != Parser{}.RRuleSet: %v / %v", set, e1, e2)
		}
		lines := strings.Split(set, "\n")
		s1, e1 = StrSliceToRRuleSet(lines)
		s2, e2 = Parser{}.RRuleSetFromLines(lines, time.UTC)
		if errText(e1) != errText(e2) || e1 == nil && (s1.String() != s2.String() || setOccurrences(s1) != setOccurrences(s2)) {
			t.Errorf("StrSliceToRRuleSet(%q) != Parser{}.RRuleSetFromLines(UTC): %v / %v", set, e1, e2)
		}
		s1, e1 = StrSliceToRRuleSetInLoc(lines, ny)
		s2, e2 = Parser{}.RRuleSetFromLines(lines, ny)
		if errText(e1) != errText(e2) || e1 == nil && (s1.String() != s2.String() || setOccurrences(s1) != setOccurrences(s2)) {
			t.Errorf("StrSliceToRRuleSetInLoc(%q) != Parser{}.RRuleSetFromLines: %v / %v", set, e1, e2)
		}
	}
}

func TestParserConcurrentUse(t *testing.T) {
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(lenient bool) {
			defer wg.Done()
			p := Parser{Lenient: lenient}
			for i := 0; i < 20; i++ {
				for _, c := range forbiddenForms {
					_, err := p.RRule(conformanceStart + c.rule)
					if lenient == (err != nil) {
						t.Errorf("lenient=%v %q: %v", lenient, c.rule, err)
					}
				}
			}
		}(g%2 == 0)
	}
	wg.Wait()
}

// TestForbiddenFormsThroughEveryEntryPoint runs each catalogue form through
// the six functions and the four methods.
func TestForbiddenFormsThroughEveryEntryPoint(t *testing.T) {
	ny, _ := time.LoadLocation("America/New_York")
	for _, c := range forbiddenForms {
		text := conformanceStart + c.rule
		line := "RRULE:" + c.rule
		lines := []string{"DTSTART:20270101T000000Z", line}
		want := c.msg + rfcRef
		setWant := "invalid RRULE line \"" + line + "\": " + want
		results := map[string]struct {
			err  error
			want string
		}{}
		_, e := StrToROption(text)
		results["StrToROption"] = struct {
			err  error
			want string
		}{e, want}
		_, e = StrToROptionInLocation(text, ny)
		results["StrToROptionInLocation"] = struct {
			err  error
			want string
		}{e, want}
		_, e = Parser{}.ROption(text, time.UTC)
		results["Parser.ROption"] = struct {
			err  error
			want string
		}{e, want}
		_, e = StrToRRule(text)
		results["StrToRRule"] = struct {
			err  error
			want string
		}{e, want}
		_, e = Parser{}.RRule(text)
		results["Parser.RRule"] = struct {
			err  error
			want string
		}{e, want}
		_, e = StrToRRuleSet(text)
		results["StrToRRuleSet"] = struct {
			err  error
			want string
		}{e, setWant}
		_, e = Parser{}.RRuleSet(text)
		results["Parser.RRuleSet"] = struct {
			err  error
			want string
		}{e, setWant}
		_, e = StrSliceToRRuleSet(lines)
		results["StrSliceToRRuleSet"] = struct {
			err  error
			want string
		}{e, setWant}
		_, e = StrSliceToRRuleSetInLoc(lines, ny)
		results["StrSliceToRRuleSetInLoc"] = struct {
			err  error
			want string
		}{e, setWant}
		_, e = Parser{}.RRuleSetFromLines(lines, time.UTC)
		results["Parser.RRuleSetFromLines"] = struct {
			err  error
			want string
		}{e, setWant}
		for name, r := range results {
			if errText(r.err) != r.want || !errors.Is(r.err, ErrNonConformingRule) {
				t.Errorf("%s(%q):\n got %v\nwant %q wrapping ErrNonConformingRule", name, c.rule, r.err, r.want)
			}
		}
		lenient := Parser{Lenient: true}
		if _, err := lenient.ROption(text, time.UTC); err != nil {
			t.Errorf("lenient ROption(%q): %v", c.rule, err)
		}
		if _, err := lenient.RRuleSet(text); err != nil {
			t.Errorf("lenient RRuleSet(%q): %v", c.rule, err)
		}
		if _, err := lenient.RRuleSetFromLines(lines, ny); err != nil {
			t.Errorf("lenient RRuleSetFromLines(%q): %v", c.rule, err)
		}
	}
}

func TestSetLineErrorsInLenientMode(t *testing.T) {
	for _, c := range setLineErrorCases {
		_, err := Parser{Lenient: true}.RRuleSet(c.set)
		if err == nil {
			t.Fatalf("%q: lenient parsed, want an error", c.set)
		}
		checkSetLineError(t, err, c.line, c.cause)
	}
}

// TestOptionsParsingChecksRanges checks that the options-returning
// functions apply RFC 5545's value ranges under the default.
func TestOptionsParsingChecksRanges(t *testing.T) {
	for _, c := range []struct{ rule, msg string }{
		{"FREQ=YEARLY;BYMONTH=13", "bymonth must be between 1 and 12"},
		{"FREQ=DAILY;BYHOUR=24", "byhour must be between 0 and 23"},
		{"FREQ=MONTHLY;BYMONTHDAY=0", "bymonthday must be between 1 and 31 or -1 and -31"},
		{"FREQ=YEARLY;BYDAY=54MO", "byday must be between 1 and 53 or -1 and -53"},
		{"FREQ=DAILY;INTERVAL=-1", "interval must be greater than 0"},
		// The default accepts BYSECOND=60, but out-of-range values keep
		// v1.10.0's text, which NewRRule also gives.
		{"FREQ=YEARLY;BYSECOND=-1", "bysecond must be between 0 and 59"},
		{"FREQ=MINUTELY;BYSECOND=61", "bysecond must be between 0 and 59"},
	} {
		for name, parse := range map[string]func(string) (*ROption, error){
			"StrToROption":           StrToROption,
			"StrToROptionInLocation": func(s string) (*ROption, error) { return StrToROptionInLocation(s, time.UTC) },
			"Parser.ROption":         func(s string) (*ROption, error) { return Parser{}.ROption(s, time.UTC) },
		} {
			_, err := parse(c.rule)
			if errText(err) != c.msg || errors.Is(err, ErrNonConformingRule) {
				t.Errorf("%s(%q) = %v, want %q without ErrNonConformingRule", name, c.rule, err, c.msg)
			}
		}
		// v1.10.0 accepted these in the options functions; lenient still does.
		if c.rule != "FREQ=DAILY;INTERVAL=-1" {
			if _, err := (Parser{Lenient: true}).ROption(c.rule, time.UTC); err != nil {
				t.Errorf("lenient ROption(%q): %v", c.rule, err)
			}
		}
		// Through RRule the text was always rejected, in both modes.
		if _, err := (Parser{Lenient: true}).RRule(c.rule); errText(err) != c.msg {
			t.Errorf("lenient RRule(%q) = %v, want %q", c.rule, err, c.msg)
		}
	}
	// RFC 5545 allows a leap second. Since v1.12.0 NewRRule accepts it too
	// in v1.12.0; 61 keeps the v1.10.0 text.
	if _, err := StrToROption("FREQ=MINUTELY;BYSECOND=60"); err != nil {
		t.Errorf("StrToROption BYSECOND=60: %v", err)
	}
	if _, err := StrToRRule("FREQ=MINUTELY;BYSECOND=60"); err != nil {
		t.Errorf("StrToRRule BYSECOND=60 = %v", err)
	}
	if _, err := StrToRRule("FREQ=MINUTELY;BYSECOND=61"); errText(err) != "bysecond must be between 0 and 59" {
		t.Errorf("StrToRRule BYSECOND=61 = %v, want NewRRule's bysecond error", err)
	}
}

// TestCheckOrder checks the error order: errors v1.10.0 already raised come
// first, with their text; then range errors; then the new checks in order.
func TestCheckOrder(t *testing.T) {
	for _, c := range []struct{ rule, msg string }{
		{"FREQ=DAILY;BYHOUR=;BYHOUR=9", "BYHOUR option has no value"},
		{"FREQ=DAILY;BYHOUR=x;BYHOUR=9", `strconv.Atoi: parsing "x": invalid syntax`},
		{"FREQ=DAILY;FREQ=WEEKLY;FOO=1", "unknown RRULE property: FOO"},
		{"FREQ=YEARLY;BYMONTH=13;BYMONTH=13", "bymonth must be between 1 and 12"},
		{"FREQ=DAILY;INTERVAL=-1;COUNT=0", "interval must be greater than 0"},
		{"FREQ=WEEKLY;BYMONTHDAY=5;BYMONTHDAY=5", "BYMONTHDAY appears more than once (BYMONTHDAY=5, then BYMONTHDAY=5); each rule part may appear only once" + rfcRef},
		{"FREQ=DAILY;BYHOUR=+9;BYHOUR=+9", "BYHOUR appears more than once (BYHOUR=+9, then BYHOUR=+9); each rule part may appear only once" + rfcRef},
		{"FREQ=DAILY;BYHOUR=+9;COUNT=0", "BYHOUR=+9 is not a valid BYHOUR value; write a number from 0 to 23 without a sign, using one or two digits" + rfcRef},
		{"FREQ=WEEKLY;COUNT=0;BYMONTHDAY=5", "COUNT=0 is not allowed; COUNT must be a whole number of 1 or more, because DTSTART counts as the first occurrence" + rfcRef},
		{"FREQ=DAILY;COUNT=3;UNTIL=20270201T000000Z;BYWEEKNO=2", "COUNT=3 and UNTIL=20270201T000000Z cannot both be used; end the rule either after a number of occurrences (COUNT) or at a time (UNTIL)" + rfcRef},
		{"FREQ=WEEKLY;BYMONTHDAY=5;BYWEEKNO=2;BYYEARDAY=1", "BYWEEKNO=2 cannot be used with FREQ=WEEKLY; BYWEEKNO only works with FREQ=YEARLY" + rfcRef},
	} {
		_, err := StrToRRule(conformanceStart + c.rule)
		if errText(err) != c.msg {
			t.Errorf("%q:\n got %v\nwant %q", c.rule, err, c.msg)
		}
	}
}

// TestMixedFaults documents that the sentinel names only the first fault:
// the lenient parser can still fail on another one.
func TestMixedFaults(t *testing.T) {
	set := "DTSTART:20270101T000000Z\nRRULE:FREQ=DAILY;COUNT=0\nRDATE:not-a-date"
	if _, err := StrToRRuleSet(set); !errors.Is(err, ErrNonConformingRule) {
		t.Errorf("default set: %v, want ErrNonConformingRule", err)
	}
	if _, err := (Parser{Lenient: true}).RRuleSet(set); err == nil || !strings.HasPrefix(err.Error(), "strToDates failed") {
		t.Errorf("lenient set: %v, want the RDATE error", err)
	}
	set = "DTSTART:20270101T000000Z\nRRULE:FREQ=DAILY;COUNT=0\nRRULE:FREQ=DAILY;BYMONTH=13"
	if _, err := StrToRRuleSet(set); !errors.Is(err, ErrNonConformingRule) {
		t.Errorf("default set of two RRULEs: %v, want ErrNonConformingRule", err)
	}
	if _, err := (Parser{Lenient: true}).RRuleSet(set); errText(err) != `invalid RRULE line "RRULE:FREQ=DAILY;BYMONTH=13": bymonth must be between 1 and 12` {
		t.Errorf("lenient set of two RRULEs: %v", err)
	}
	// Until v1.11.1 the lenient parser then failed on BYSECOND=60. Since
	// v1.12.0 NewRRule accepts the leap second, so the lenient
	// parser builds the rule, which has no occurrences.
	rule := "DTSTART:20270101T000000Z\nRRULE:FREQ=MINUTELY;BYSECOND=60;COUNT=0"
	countMsg := "COUNT=0 is not allowed; COUNT must be a whole number of 1 or more, because DTSTART counts as the first occurrence" + rfcRef
	if _, err := StrToROption(rule); errText(err) != countMsg || !errors.Is(err, ErrNonConformingRule) {
		t.Errorf("default ROption: %v", err)
	}
	if _, err := (Parser{Lenient: true}).ROption(rule, time.UTC); err != nil {
		t.Errorf("lenient ROption: %v", err)
	}
	if _, err := StrToRRule(rule); errText(err) != countMsg {
		t.Errorf("default RRule: %v", err)
	}
	if r, err := (Parser{Lenient: true}).RRule(rule); err != nil || len(r.All()) != 0 {
		t.Errorf("lenient RRule: %v", err)
	}
	if _, err := StrToRRuleSet(rule); !errors.Is(err, ErrNonConformingRule) {
		t.Errorf("default set: %v", err)
	}
	if s, err := (Parser{Lenient: true}).RRuleSet(rule); err != nil || len(s.All()) != 0 {
		t.Errorf("lenient set: %v", err)
	}
}

// TestUnchangedPaths pins behaviour this release keeps on purpose.
func TestUnchangedPaths(t *testing.T) {
	start := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	// C-004: in code, zero means "not set": Interval 0 is 1, Count 0 is unbounded.
	r, err := NewRRule(ROption{Freq: DAILY, Dtstart: start, Interval: 0, Count: 0})
	if err != nil {
		t.Fatal(err)
	}
	if got := occurrencesString(r); !strings.HasPrefix(got, "2027-01-01T00:00:00Z,2027-01-02T00:00:00Z") || strings.Count(got, ",") != 15 {
		t.Errorf("zero Interval and Count: %s", got)
	}
	// C-004: a forbidden combination built in code still builds and evaluates.
	r, err = NewRRule(ROption{Freq: WEEKLY, Dtstart: start, Bymonthday: []int{5}, Count: 2})
	if err != nil {
		t.Fatal(err)
	}
	if got := occurrencesString(r); got != "2027-01-05T00:00:00Z,2027-02-05T00:00:00Z" {
		t.Errorf("code-built WEEKLY with BYMONTHDAY: %s", got)
	}
	// C-005 of v1.11.0 kept part names case-sensitive. v1.12.0 makes names
	// and enumerated values case-insensitive in both modes (RFC 5545 section
	// 2), so lower case now
	// parses. An unknown name is still reported as written.
	for _, p := range []Parser{{}, {Lenient: true}} {
		if _, err := p.RRule("freq=daily"); err != nil {
			t.Errorf("lenient=%v lowercase: %v", p.Lenient, err)
		}
		if _, err := p.RRule("FREQ=DAILY;foo=1"); errText(err) != "unknown RRULE property: foo" {
			t.Errorf("lenient=%v unknown lowercase: %v", p.Lenient, err)
		}
	}
	// C-005: EXRULE is still not checked for conformance.
	for _, p := range []Parser{{}, {Lenient: true}} {
		if _, err := p.RRuleSet("DTSTART:20270101T000000Z\nRRULE:FREQ=DAILY;COUNT=2\nEXRULE:FREQ=WEEKLY;BYMONTHDAY=5;COUNT=0"); err != nil {
			t.Errorf("lenient=%v EXRULE: %v", p.Lenient, err)
		}
	}
	// RFC 5545 says BYHOUR, BYMINUTE and BYSECOND with a DATE DTSTART "MUST be
	// ignored". v1.11.0 kept v1.10.0's behaviour and honoured them; v1.12.0
	// ignores them in both modes, so the occurrences are the
	// dates at midnight.
	for _, p := range []Parser{{}, {Lenient: true}} {
		r, err := p.RRule("DTSTART;VALUE=DATE:20270101\nRRULE:FREQ=DAILY;BYHOUR=9;COUNT=2")
		if err != nil {
			t.Fatalf("lenient=%v DATE start: %v", p.Lenient, err)
		}
		if got := occurrencesString(r); got != "2027-01-01T00:00:00Z,2027-01-02T00:00:00Z" {
			t.Errorf("lenient=%v DATE start: %s", p.Lenient, got)
		}
		s, err := p.RRuleSet("DTSTART;VALUE=DATE:20270101\nRRULE:FREQ=DAILY;BYHOUR=9,17;BYMINUTE=30;COUNT=3")
		if err != nil {
			t.Fatalf("lenient=%v DATE start set: %v", p.Lenient, err)
		}
		if got := s.All(); len(got) != 3 || got[1].Format(time.RFC3339) != "2027-01-02T00:00:00Z" {
			t.Errorf("lenient=%v DATE start set: %v", p.Lenient, got)
		}
	}
}
