package rrule

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

// Integration tests for VTIMEZONE components in parsed text: every entry
// point reads text by component, compiles each VTIMEZONE once before reading
// any property, and
// resolves a TZID the text defines to that definition first.

// ---------------------------------------------------------------------------
// Entry points.

// parseResult is what one entry point produced: the occurrences, String(),
// and, for set entry points, the set itself.
type parseResult struct {
	all []time.Time
	str string
	set *Set
}

// parseEntry is one of the ten entry points that read multi-line text. rule
// is true for the five that read rule text (one DTSTART and one RRULE).
type parseEntry struct {
	name  string
	rule  bool
	parse func(text string) (parseResult, error)
}

func vpRuleResult(opt *ROption, err error) (parseResult, error) {
	if err != nil {
		return parseResult{}, err
	}
	r, err := NewRRule(*opt)
	if err != nil {
		return parseResult{}, err
	}
	return parseResult{all: vpFirst(r.Iterator()), str: r.String()}, nil
}

func vpRRuleResult(r *RRule, err error) (parseResult, error) {
	if err != nil {
		return parseResult{}, err
	}
	return parseResult{all: vpFirst(r.Iterator()), str: r.String()}, nil
}

func vpSetResult(s *Set, err error) (parseResult, error) {
	if err != nil {
		return parseResult{}, err
	}
	return parseResult{all: vpFirst(s.Iterator()), str: s.String(), set: s}, nil
}

// vpMaxOccurrences bounds the occurrences an entry point's result holds. The
// fixtures produce far fewer; a fuzzed rule may have no end, and listing it
// all would exhaust memory.
const vpMaxOccurrences = 1000

// An entry point's result holds at most vpMaxOccurrences occurrences, so a
// fuzzed rule with no end cannot exhaust memory.
func TestVPResultBounded(t *testing.T) {
	got, err := vpSetResult(StrToRRuleSet("DTSTART:20250101T000000Z\nRRULE:FREQ=SECONDLY"))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.all) != vpMaxOccurrences {
		t.Fatalf("%d occurrences, want %d", len(got.all), vpMaxOccurrences)
	}
}

// vpFirst returns at most vpMaxOccurrences occurrences from next.
func vpFirst(next Next) []time.Time {
	var out []time.Time
	for len(out) < vpMaxOccurrences {
		t, ok := next()
		if !ok {
			break
		}
		out = append(out, t)
	}
	return out
}

// vpLines splits text into lines, as a caller of the slice entry points
// would.
func vpLines(text string) []string { return strings.Split(text, "\n") }

// vpFoldedElements splits text into lines and folds every line longer than
// ten bytes into a first element and continuation elements that start with
// a space.
func vpFoldedElements(text string) []string {
	var out []string
	for _, line := range vpLines(text) {
		for len(line) > 10 {
			out = append(out, line[:10])
			line = " " + line[10:]
		}
		out = append(out, line)
	}
	return out
}

// vpFoldedText folds every line of text longer than ten bytes with CRLF and a
// space, as calendar clients write it.
func vpFoldedText(text string) string { return strings.Join(vpFoldedElements(text), "\r\n") }

// vpEntryPoints returns the ten entry points for a Parser. The StrTo*
// functions take no Parser, so they are included only for the zero Parser.
func vpEntryPoints(p Parser) []parseEntry {
	var es []parseEntry
	zero := !p.Lenient && p.Resolver == nil
	if zero {
		es = append(es,
			parseEntry{"StrToROption", true, func(s string) (parseResult, error) { return vpRuleResult(StrToROption(s)) }},
			parseEntry{"StrToROptionInLocation", true, func(s string) (parseResult, error) {
				return vpRuleResult(StrToROptionInLocation(s, time.UTC))
			}},
			parseEntry{"StrToRRule", true, func(s string) (parseResult, error) { return vpRRuleResult(StrToRRule(s)) }},
			parseEntry{"StrToRRuleSet", false, func(s string) (parseResult, error) { return vpSetResult(StrToRRuleSet(s)) }},
			parseEntry{"StrToRRuleSet/folded", false, func(s string) (parseResult, error) {
				return vpSetResult(StrToRRuleSet(vpFoldedText(s)))
			}},
			parseEntry{"StrSliceToRRuleSet", false, func(s string) (parseResult, error) {
				return vpSetResult(StrSliceToRRuleSet(vpLines(s)))
			}},
			parseEntry{"StrSliceToRRuleSet/folded", false, func(s string) (parseResult, error) {
				return vpSetResult(StrSliceToRRuleSet(vpFoldedElements(s)))
			}},
			parseEntry{"StrSliceToRRuleSetInLoc", false, func(s string) (parseResult, error) {
				return vpSetResult(StrSliceToRRuleSetInLoc(vpLines(s), time.UTC))
			}},
			parseEntry{"StrSliceToRRuleSetInLoc/folded", false, func(s string) (parseResult, error) {
				return vpSetResult(StrSliceToRRuleSetInLoc(vpFoldedElements(s), time.UTC))
			}},
		)
	}
	es = append(es,
		parseEntry{"Parser.ROption", true, func(s string) (parseResult, error) { return vpRuleResult(p.ROption(s, time.UTC)) }},
		parseEntry{"Parser.ROption/folded", true, func(s string) (parseResult, error) {
			return vpRuleResult(p.ROption(vpFoldedText(s), time.UTC))
		}},
		parseEntry{"Parser.RRule", true, func(s string) (parseResult, error) { return vpRRuleResult(p.RRule(s)) }},
		parseEntry{"Parser.RRuleSet", false, func(s string) (parseResult, error) { return vpSetResult(p.RRuleSet(s)) }},
		parseEntry{"Parser.RRuleSet/folded", false, func(s string) (parseResult, error) {
			return vpSetResult(p.RRuleSet(vpFoldedText(s)))
		}},
		parseEntry{"Parser.RRuleSetFromLines", false, func(s string) (parseResult, error) {
			return vpSetResult(p.RRuleSetFromLines(vpLines(s), time.UTC))
		}},
		parseEntry{"Parser.RRuleSetFromLines/folded", false, func(s string) (parseResult, error) {
			return vpSetResult(p.RRuleSetFromLines(vpFoldedElements(s), time.UTC))
		}},
	)
	return es
}

// vpModes is the default and the Lenient Parser.
var vpModes = []Parser{{}, {Lenient: true}}

func vpMode(p Parser) string {
	if p.Lenient {
		return "lenient"
	}
	return "default"
}

// vpEachEntry runs f for every entry point in both modes. With setOnly, the
// rule entry points are skipped (the text holds more than DTSTART and RRULE).
func vpEachEntry(t *testing.T, setOnly bool, f func(t *testing.T, e parseEntry)) {
	t.Helper()
	for _, p := range vpModes {
		for _, e := range vpEntryPoints(p) {
			if setOnly && e.rule {
				continue
			}
			e := e
			t.Run(vpMode(p)+"/"+e.name, func(t *testing.T) { f(t, e) })
		}
	}
}

// vpWantInstants checks occurrences against RFC 3339 instants with offsets.
func vpWantInstants(t *testing.T, got []time.Time, want ...string) {
	t.Helper()
	var g []string
	for _, v := range got {
		g = append(g, v.Format(time.RFC3339))
	}
	if strings.Join(g, " ") != strings.Join(want, " ") {
		t.Errorf("occurrences = %v, want %v", g, want)
	}
}

// ---------------------------------------------------------------------------
// Fixtures.

// berlinDef defines Europe/Berlin as CET and CEST, the last Sundays of
// October and March.
var berlinDef = vtzText("Europe/Berlin", setposDaylight, setposStandard)

// briefExample is a commonly misread example: a VTIMEZONE defining
// Foo, then a set whose DTSTART names the IANA zone Europe/Berlin.
const briefExample = `BEGIN:VTIMEZONE
TZID:Foo
BEGIN:STANDARD
DTSTART:19701025T030000
RRULE:FREQ=YEARLY;BYMONTH=10;BYDAY=-1SU
TZOFFSETFROM:+0200
TZOFFSETTO:+0100
END:STANDARD
END:VTIMEZONE
DTSTART;TZID=Europe/Berlin:20250101T090000
RRULE:FREQ=DAILY;COUNT=2`

// outlookEvent is an Outlook-shaped calendar: a VTIMEZONE and one VEVENT.
var outlookEvent = "BEGIN:VCALENDAR\n" + outlookEastern + `
BEGIN:VEVENT
DTSTART;TZID=Eastern Standard Time:20250307T090000
RRULE:FREQ=DAILY;COUNT=3
END:VEVENT
END:VCALENDAR`

var outlookWant = []string{"2025-03-07T09:00:00-05:00", "2025-03-08T09:00:00-05:00", "2025-03-09T09:00:00-04:00"}

// ---------------------------------------------------------------------------
// Cases 1 to 4: occurrences.

// The commonly misread example. v1.14.0 ignored the BEGIN and END
// lines, took the VTIMEZONE's DTSTART as the set's (floating, so UTC) and the
// last RRULE, and gave 1970-10-25T03:00:00Z and 1970-10-26T03:00:00Z; the
// rule entry points rejected the text ("invalid RRULE string").
func TestVTimezoneParseBriefExample(t *testing.T) {
	skipSlowCompile(t)
	vpEachEntry(t, false, func(t *testing.T, e parseEntry) {
		got, err := e.parse(briefExample)
		if err != nil {
			t.Fatal(err)
		}
		vpWantInstants(t, got.all, "2025-01-01T09:00:00+01:00", "2025-01-02T09:00:00+01:00")
		if got.all[0].Location().String() != "Europe/Berlin" {
			t.Errorf("location = %q, want Europe/Berlin", got.all[0].Location())
		}
		if !strings.Contains(got.str, "RRULE:FREQ=DAILY;COUNT=2") || strings.Contains(got.str, "YEARLY") {
			t.Errorf("String() = %q, want the DAILY rule only", got.str)
		}
	})
	// The same text with the VTIMEZONE defining the DTSTART's own name: the
	// DTSTART is in the defined zone, and its STANDARD and DAYLIGHT lines
	// play no part in the set.
	text := berlinDef + "\nDTSTART;TZID=Europe/Berlin:20250101T090000\nRRULE:FREQ=DAILY;COUNT=2"
	iana, _ := time.LoadLocation("Europe/Berlin")
	vpEachEntry(t, false, func(t *testing.T, e parseEntry) {
		got, err := e.parse(text)
		if err != nil {
			t.Fatal(err)
		}
		vpWantInstants(t, got.all, "2025-01-01T09:00:00+01:00", "2025-01-02T09:00:00+01:00")
		if loc := got.all[0].Location(); loc == iana || loc.String() != "Europe/Berlin" {
			t.Errorf("location = %p %q, want the defined Europe/Berlin", loc, loc)
		}
		if got.set != nil && (len(got.set.GetRDate()) != 0 || len(got.set.GetExDate()) != 0) {
			t.Errorf("set has RDATEs or EXDATEs: %q", got.str)
		}
	})
}

// An Outlook-shaped event whose zone only its VTIMEZONE defines.
// v1.14.0 failed to load "Eastern Standard Time".
func TestVTimezoneParseOutlookEvent(t *testing.T) {
	skipSlowCompile(t)
	vpEachEntry(t, false, func(t *testing.T, e parseEntry) {
		got, err := e.parse(outlookEvent)
		if err != nil {
			t.Fatal(err)
		}
		vpWantInstants(t, got.all, outlookWant...)
		if want := "DTSTART;TZID=Eastern Standard Time:20250307T090000\nRRULE:FREQ=DAILY;COUNT=3"; got.str != want {
			t.Errorf("String() = %q, want %q", got.str, want)
		}
	})
}

// A VTIMEZONE after the lines that use it gives the same result: every zone
// is compiled before any property is read.
func TestVTimezoneParseForwardReference(t *testing.T) {
	skipSlowCompile(t)
	text := `BEGIN:VCALENDAR
BEGIN:VEVENT
DTSTART;TZID=Eastern Standard Time:20250307T090000
RRULE:FREQ=DAILY;COUNT=3
END:VEVENT
` + outlookEastern + "\nEND:VCALENDAR"
	vpEachEntry(t, false, func(t *testing.T, e parseEntry) {
		got, err := e.parse(text)
		if err != nil {
			t.Fatal(err)
		}
		vpWantInstants(t, got.all, outlookWant...)
	})
	// Bare set text, the zone last.
	bare := "DTSTART;TZID=Eastern Standard Time:20250307T090000\nRRULE:FREQ=DAILY;COUNT=3\n" + outlookEastern
	vpEachEntry(t, false, func(t *testing.T, e parseEntry) {
		got, err := e.parse(bare)
		if err != nil {
			t.Fatal(err)
		}
		vpWantInstants(t, got.all, outlookWant...)
	})
}

// A VTIMEZONE named America/New_York defines that name, even though
// time.LoadLocation can load it. Here daylight time starts on the
// first Sunday of March, a week before IANA's second Sunday.
func TestVTimezoneParseShadowsIANA(t *testing.T) {
	skipSlowCompile(t)
	def := vtzText("America/New_York",
		obsText("STANDARD", "19701101T020000", "-0400", "-0500", "RRULE:FREQ=YEARLY;BYMONTH=11;BYDAY=1SU", "TZNAME:EST"),
		obsText("DAYLIGHT", "19700301T020000", "-0500", "-0400", "RRULE:FREQ=YEARLY;BYMONTH=3;BYDAY=1SU", "TZNAME:EDT"))
	text := def + "\nDTSTART;TZID=America/New_York:20250301T090000\nRRULE:FREQ=DAILY;COUNT=3"
	vpEachEntry(t, false, func(t *testing.T, e parseEntry) {
		got, err := e.parse(text)
		if err != nil {
			t.Fatal(err)
		}
		// 2025-03-02 is the first Sunday; IANA would give -05:00 until 03-09.
		vpWantInstants(t, got.all, "2025-03-01T09:00:00-05:00", "2025-03-02T09:00:00-04:00", "2025-03-03T09:00:00-04:00")
	})
}

// ---------------------------------------------------------------------------
// Case 5: the Resolver for undefined names.

// vpCountingResolver records each name it is asked for, and resolves
// "Pacific Test" to a fixed zone.
type vpCountingResolver struct {
	mu    sync.Mutex
	calls []string
}

func (c *vpCountingResolver) ResolveTZID(name string) (*time.Location, error) {
	c.mu.Lock()
	c.calls = append(c.calls, name)
	c.mu.Unlock()
	if name == "Pacific Test" {
		return time.FixedZone("PT", -8*3600), nil
	}
	return nil, fmt.Errorf("unknown zone %q", name)
}

// Text holding a defined zone and two undefined names, one loadable and one
// not: the Resolver is asked only for the unloadable one, as often and in
// the same order as v1.14.0 asked for it. The expected calls were recorded
// from v1.14.0 (pre-VTIMEZONE code) with the zone-free text below, whose
// undefined-name lines are the same.
func TestVTimezoneParseResolverUnchanged(t *testing.T) {
	undefined := `DTSTART;TZID=Pacific Test:20250307T090000
RRULE:FREQ=DAILY;COUNT=2
RDATE;TZID=America/Chicago:20250310T090000
RDATE;TZID=Pacific Test:20250311T090000,20250312T090000
EXDATE;TZID=Pacific Test:20250308T090000`
	// v1.14.0: DTSTART is read once, before the other lines, then each RDATE
	// and EXDATE value list once.
	wantCalls := []string{"Pacific Test", "Pacific Test", "Pacific Test"}
	withZone := outlookEastern + "\n" + undefined + `
RDATE;TZID=Eastern Standard Time:20250313T090000
EXDATE;TZID=Eastern Standard Time:20250314T090000`
	for _, lenient := range []bool{false, true} {
		for _, text := range []string{undefined, withZone} {
			c := &vpCountingResolver{}
			p := Parser{Lenient: lenient, Resolver: c}
			set, err := p.RRuleSet(text)
			if err != nil {
				t.Fatalf("lenient=%v: %v", lenient, err)
			}
			if strings.Join(c.calls, "|") != strings.Join(wantCalls, "|") {
				t.Errorf("lenient=%v zone=%v: Resolver calls = %q, want %q", lenient, text != undefined, c.calls, wantCalls)
			}
			if text == withZone {
				rd := set.GetRDate()
				if got := rd[len(rd)-1].Format(time.RFC3339); got != "2025-03-13T09:00:00-04:00" {
					t.Errorf("RDATE in the defined zone = %s", got)
				}
			}
		}
	}
	// The rule path asks the Resolver in the same way.
	c := &vpCountingResolver{}
	if _, err := (Parser{Resolver: c}).RRule(outlookEastern + "\nDTSTART;TZID=Pacific Test:20250307T090000\nRRULE:FREQ=DAILY;COUNT=2"); err != nil {
		t.Fatal(err)
	}
	if strings.Join(c.calls, "|") != "Pacific Test" {
		t.Errorf("rule path Resolver calls = %q, want [Pacific Test]", c.calls)
	}
}

// ---------------------------------------------------------------------------
// Case 6: errors in both modes.

func TestVTimezoneParseErrors(t *testing.T) {
	skipSlowCompile(t)
	rule := "DTSTART;TZID=Eastern Standard Time:20250307T090000\nRRULE:FREQ=DAILY;COUNT=3"
	bad := vtzText("Unused", obsText("STANDARD", "19701101T020000", "-0400", "-2500"))
	cases := []struct {
		name, text, want string
	}{
		{"duplicate TZID", outlookEastern + "\n" + outlookEastern + "\n" + rule, "defined twice"},
		{"invalid unused VTIMEZONE", outlookEastern + "\n" + bad + "\n" + rule, "VTIMEZONE Unused:"},
		{"unbalanced BEGIN", outlookEastern + "\nBEGIN:VEVENT\n" + rule, "has no END"},
		{"stray END", outlookEastern + "\n" + rule + "\nEND:VEVENT", "unmatched END"},
		{"two VEVENTs", outlookEastern + "\nBEGIN:VEVENT\n" + rule + "\nEND:VEVENT\nBEGIN:VEVENT\n" + rule + "\nEND:VEVENT",
			"more than one candidate component"},
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			vpEachEntry(t, false, func(t *testing.T, e parseEntry) {
				_, err := e.parse(c.text)
				if err == nil || !strings.Contains(err.Error(), c.want) {
					t.Errorf("error = %v, want one containing %q", err, c.want)
				}
			})
		})
	}
}

// ---------------------------------------------------------------------------
// Case 7: compatibility rows.

// Each wrapped text gives the result of the same text without the wrapper.
// The set entry points gave that result in v1.14.0 too; the rule entry points
// rejected any BEGIN line.
func TestVTimezoneParseCompatibilityRows(t *testing.T) {
	rule := "DTSTART;TZID=America/New_York:20250307T090000\nRRULE:FREQ=DAILY;COUNT=3"
	deep := "BEGIN:VCALENDAR\nBEGIN:VEVENT\n" + rule
	var tail string
	for i := 0; i < 12; i++ {
		deep += fmt.Sprintf("\nBEGIN:X-LEVEL%d\nX-PROP:%d", i, i)
		tail = fmt.Sprintf("\nEND:X-LEVEL%d", i) + tail
	}
	deep += tail + "\nEND:VEVENT\nEND:VCALENDAR"
	// setOnly rows hold properties other than DTSTART and RRULE in the
	// candidate component, which rule text does not accept, with or without
	// a wrapper.
	rows := []struct {
		name, text string
		setOnly    bool
	}{
		{"VEVENT wrapper", "BEGIN:VEVENT\n" + rule + "\nEND:VEVENT", false},
		{"VCALENDAR wrapper", "BEGIN:VCALENDAR\n" + rule + "\nEND:VCALENDAR", false},
		{"VCALENDAR wrapper with properties", "BEGIN:VCALENDAR\nVERSION:2.0\nPRODID:-//Example//EN\n" + rule + "\nEND:VCALENDAR", true},
		{"VCALENDAR and VEVENT", "BEGIN:VCALENDAR\nVERSION:2.0\nBEGIN:VEVENT\n" + rule + "\nEND:VEVENT\nEND:VCALENDAR", false},
		{"VCALENDAR and VEVENT with properties", "BEGIN:VCALENDAR\nVERSION:2.0\nBEGIN:VEVENT\nUID:1\n" + rule + "\nEND:VEVENT\nEND:VCALENDAR", true},
		{"VALARM", "BEGIN:VEVENT\n" + rule + "\nBEGIN:VALARM\nACTION:DISPLAY\nTRIGGER:-PT15M\nEND:VALARM\nEND:VEVENT", false},
		{"lower-case delimiters", "begin:vevent\n" + rule + "\nend:vevent", false},
		{"deep zone-free nesting", deep, false},
	}
	ref, err := StrToRRuleSet(rule)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		row := row
		t.Run(row.name, func(t *testing.T) {
			vpEachEntry(t, row.setOnly, func(t *testing.T, e parseEntry) {
				got, err := e.parse(row.text)
				if err != nil {
					t.Fatal(err)
				}
				if !vpTimesEqual(got.all, ref.All()) || got.str != ref.String() {
					t.Errorf("got %v %q, want %v %q", got.all, got.str, ref.All(), ref.String())
				}
			})
		})
	}
}

func vpTimesEqual(a, b []time.Time) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		an, ao := a[i].Zone()
		bn, bo := b[i].Zone()
		if !a[i].Equal(b[i]) || a[i].Location().String() != b[i].Location().String() || an != bn || ao != bo {
			return false
		}
	}
	return true
}

// ---------------------------------------------------------------------------
// Case 8: malformed zone-free text keeps v1.14.0's errors.

// The expected errors are v1.14.0's, recorded from the pre-VTIMEZONE code.
func TestVTimezoneParseZoneFreeErrors(t *testing.T) {
	cases := []struct {
		text      string
		set, rule string // v1.14.0 errors on the set and rule paths
	}{
		{"DTSTART:20250101T090000Z\nRRULE FREQ=DAILY", "bad format RRULE FREQ=DAILY", "bad format RRULE FREQ=DAILY"},
		{"DTSTART;FOO:20250101T090000Z\nRRULE:FREQ=DAILY",
			"DTSTART: DTSTART unsupported parameter: FOO", "DTSTART: DTSTART unsupported parameter: FOO"},
		{"DTSTART:2025010\nRRULE:FREQ=DAILY",
			`DTSTART: DTSTART: parsing time "2025010" as "20060102T150405Z": cannot parse "0" as "02"`,
			`DTSTART: DTSTART: parsing time "2025010" as "20060102T150405Z": cannot parse "0" as "02"`},
		{"DTSTART:20250101T090000Z\nRRULE:FREQ=DAILY\nRDATE;X:20250102T090000Z",
			"strToDates failed: bad dates param: unsupported: X", "invalid RRULE string"},
		{"DTSTART:20250101T090000Z\nRRULE:FREQ=DAILY\nfoo", "bad format FOO", "invalid RRULE string"},
		{"DTSTART;TZID=Nowhere/Zone:20250101T090000\nRRULE:FREQ=DAILY",
			"DTSTART: unknown time zone Nowhere/Zone", "DTSTART: unknown time zone Nowhere/Zone"},
	}
	for _, c := range cases {
		for _, p := range vpModes {
			_, err := p.RRuleSet(c.text)
			if err == nil || err.Error() != c.set {
				t.Errorf("%s set %q: error = %v, want %q", vpMode(p), c.text, err, c.set)
			}
			_, err = p.RRuleSetFromLines(vpLines(c.text), time.UTC)
			if err == nil || err.Error() != c.set {
				t.Errorf("%s lines %q: error = %v, want %q", vpMode(p), c.text, err, c.set)
			}
			_, err = p.ROption(c.text, time.UTC)
			if err == nil || err.Error() != c.rule {
				t.Errorf("%s rule %q: error = %v, want %q", vpMode(p), c.text, err, c.rule)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Case 9: one location per definition.

func TestVTimezoneParseIdentity(t *testing.T) {
	text := outlookEastern + `
DTSTART;TZID=Eastern Standard Time:20250301T090000
RRULE:FREQ=DAILY;UNTIL=20250430T130000Z
RDATE;TZID=Eastern Standard Time:20250501T090000
RDATE;VALUE=PERIOD;TZID=Eastern Standard Time:20250502T090000/PT1H
EXDATE;TZID=Eastern Standard Time:20250305T090000`
	for _, p := range vpModes {
		set, err := p.RRuleSet(text)
		if err != nil {
			t.Fatal(err)
		}
		loc := set.GetDTStart().Location()
		if loc.String() != "Eastern Standard Time" {
			t.Fatalf("DTSTART location %q", loc)
		}
		for _, v := range append(set.GetRDate(), set.GetExDate()...) {
			if v.Location() != loc {
				t.Errorf("%v: location %p, want the DTSTART's %p", v, v.Location(), loc)
			}
		}
		if set.GetRRule().GetDTStart().Location() != loc {
			t.Errorf("rule DTSTART has another location")
		}
		clone := set.Clone()
		if clone.GetDTStart().Location() != loc || clone.GetRDate()[0].Location() != loc {
			t.Errorf("Clone changed the location")
		}
		// The set stays eligible for positioned queries (#41, condition S1).
		seen := nearInstall(t)
		x := time.Date(2025, 3, 20, 12, 0, 0, 0, loc)
		nearSetCheck(t, seen, "defined zone", set, x, 72*time.Hour, 3, nearPositioned)
	}
	// Two parses of the same text never share a location.
	a, _ := StrToRRuleSet(text)
	b, _ := StrToRRuleSet(text)
	if a.GetDTStart().Location() == b.GetDTStart().Location() {
		t.Errorf("two parses share one location")
	}
}

// ---------------------------------------------------------------------------
// Case 10: concurrent parses with different definitions of one name.

func TestVTimezoneParseConcurrent(t *testing.T) {
	def := func(off string) string {
		return vtzText("Example/Zone", obsText("STANDARD", "19700101T000000", off, off))
	}
	texts := map[string]string{
		"+0100": def("+0100") + "\nDTSTART;TZID=Example/Zone:20250101T090000\nRRULE:FREQ=DAILY;COUNT=2",
		"+0530": def("+0530") + "\nDTSTART;TZID=Example/Zone:20250101T090000\nRRULE:FREQ=DAILY;COUNT=2",
	}
	var wg sync.WaitGroup
	for want, text := range texts {
		want, text := want, text
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				set, err := StrToRRuleSet(text)
				if err != nil {
					t.Error(err)
					return
				}
				for _, v := range set.All() {
					if got := v.Format("-0700"); got != want {
						t.Errorf("offset %s, want %s", got, want)
						return
					}
				}
			}
		}()
	}
	wg.Wait()
}

// ---------------------------------------------------------------------------
// Case 11: DATE and PERIOD values in a defined zone.

func TestVTimezoneParseDateAndPeriodValues(t *testing.T) {
	text := outlookEastern + `
DTSTART;TZID=Eastern Standard Time:20250307T090000
RRULE:FREQ=DAILY;COUNT=4
RDATE;VALUE=DATE:20250320
EXDATE;VALUE=DATE:20250308
RDATE;VALUE=PERIOD;TZID=Eastern Standard Time:20250321T100000/20250321T110000`
	for _, p := range vpModes {
		set, err := p.RRuleSet(text)
		if err != nil {
			t.Fatal(err)
		}
		vpWantInstants(t, set.All(), "2025-03-07T09:00:00-05:00", "2025-03-09T09:00:00-04:00",
			"2025-03-10T09:00:00-04:00", "2025-03-20T00:00:00-04:00", "2025-03-21T10:00:00-04:00")
		back, err := p.RRuleSet(outlookEastern + "\n" + set.String())
		if err != nil {
			t.Fatal(err)
		}
		if !vpInstantsEqual(back.All(), set.All()) || back.String() != set.String() {
			t.Errorf("round trip: %q gives %v", set.String(), back.All())
		}
	}
}

func vpInstantsEqual(a, b []time.Time) bool {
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

// ---------------------------------------------------------------------------
// Case 12: TZID matching.

func TestVTimezoneParseTZIDMatching(t *testing.T) {
	zone := func(tzid string) string {
		return vtzText(tzid, obsText("STANDARD", "19700101T000000", "+0300", "+0300"))
	}
	cases := []struct{ name, def, param, tzid string }{
		{"quoted parameter", zone("Eastern Zone"), `"Eastern Zone"`, "Eastern Zone"},
		{"punctuation", zone(`A\,B\;C:D`), `"A,B;C:D"`, "A,B;C:D"},
		{"leading slash", zone("/example.org/Zone"), "/example.org/Zone", "/example.org/Zone"},
	}
	for _, c := range cases {
		text := c.def + "\nDTSTART;TZID=" + c.param + ":20250101T090000\nRRULE:FREQ=DAILY;COUNT=1\n" +
			"RDATE;TZID=" + c.param + ":20250105T090000"
		for _, p := range vpModes {
			set, err := p.RRuleSet(text)
			if err != nil {
				t.Errorf("%s: %v", c.name, err)
				continue
			}
			vpWantInstants(t, set.All(), "2025-01-01T09:00:00+03:00", "2025-01-05T09:00:00+03:00")
			if got := set.GetDTStart().Location().String(); got != c.tzid {
				t.Errorf("%s: location %q, want %q", c.name, got, c.tzid)
			}
			want := "DTSTART;TZID=" + tzidParam(c.tzid) + ":20250101T090000"
			if !strings.HasPrefix(set.String(), want+"\n") {
				t.Errorf("%s: String() = %q, want it to start with %q", c.name, set.String(), want)
			}
		}
	}
	// A TZID the text does not define, differing only in case, is not
	// matched.
	if _, err := StrToRRuleSet(zone("Eastern Zone") + "\nDTSTART;TZID=eastern zone:20250101T090000"); err == nil {
		t.Errorf("a TZID differing in case matched the definition")
	}
}

// ---------------------------------------------------------------------------
// Writer.

// Parsed text with a punctuated defined name writes it quoted, and reads
// back with the VTIMEZONE prepended.
func TestVTimezoneWriteParsedPunctuated(t *testing.T) {
	def := vtzText(`A\,B`, outlookStandard, outlookDaylight)
	text := def + "\nDTSTART;TZID=\"A,B\":20250307T090000\nRRULE:FREQ=DAILY;COUNT=3\nRDATE;TZID=\"A,B\":20250320T090000"
	for _, p := range vpModes {
		set, err := p.RRuleSet(text)
		if err != nil {
			t.Fatal(err)
		}
		want := "DTSTART;TZID=\"A,B\":20250307T090000\nRRULE:FREQ=DAILY;COUNT=3\nRDATE;TZID=\"A,B\":20250320T090000"
		if set.String() != want {
			t.Errorf("String() = %q, want %q", set.String(), want)
		}
		back, err := p.RRuleSet(def + "\n" + set.String())
		if err != nil {
			t.Fatal(err)
		}
		if !vpInstantsEqual(back.All(), set.All()) {
			t.Errorf("read back %v, want %v", back.All(), set.All())
		}
	}
}

// A ParseVTimezone location with a punctuated name, used in code: DTSTART
// and the set's local-time fallback quote the name. (A PERIOD RDATE cannot
// be built in code; parsed ones take the metadata path.)
func TestVTimezoneWriteCodeLocationQuoted(t *testing.T) {
	loc, err := ParseVTimezone(vtzText(`A\;B`, outlookStandard, outlookDaylight))
	if err != nil {
		t.Fatal(err)
	}
	if loc.String() != "A;B" {
		t.Fatalf("name %q", loc)
	}
	start := time.Date(2025, 3, 7, 9, 0, 0, 0, loc)
	r, err := NewRRule(ROption{Freq: DAILY, Count: 3, Dtstart: start})
	if err != nil {
		t.Fatal(err)
	}
	if want := "DTSTART;TZID=\"A;B\":20250307T090000\nRRULE:FREQ=DAILY;COUNT=3"; r.String() != want {
		t.Errorf("RRule String() = %q, want %q", r.String(), want)
	}
	set := &Set{}
	set.DTStart(start)
	set.RRule(r)
	set.RDate(time.Date(2025, 3, 20, 9, 0, 0, 0, loc))
	set.ExDate(time.Date(2025, 3, 8, 9, 0, 0, 0, loc))
	want := "DTSTART;TZID=\"A;B\":20250307T090000\nRRULE:FREQ=DAILY;COUNT=3\n" +
		"RDATE;TZID=\"A;B\":20250320T090000\nEXDATE;TZID=\"A;B\":20250308T090000"
	if set.String() != want {
		t.Errorf("Set String() = %q, want %q", set.String(), want)
	}
	p := Parser{Resolver: TZIDResolverFunc(func(name string) (*time.Location, error) {
		if name == loc.String() {
			return loc, nil
		}
		return nil, fmt.Errorf("unknown zone %q", name)
	})}
	back, err := p.RRuleSet(set.String())
	if err != nil {
		t.Fatal(err)
	}
	if !vpTimesEqual(back.All(), set.All()) {
		t.Errorf("read back %v, want %v", back.All(), set.All())
	}
}

// A location named UTC with a non-zero offset, used in code: DTSTART is
// written with its TZID and local time, not with Z. Its RDATE and EXDATE are
// written in UTC, as before. time.UTC and a zero-offset location named UTC
// keep Z.
func TestVTimezoneWriteUTCName(t *testing.T) {
	plusOne := time.FixedZone("UTC", 3600)
	cases := []struct {
		loc   *time.Location
		start string
	}{
		{plusOne, "DTSTART;TZID=UTC:20250307T090000"},
		{time.UTC, "DTSTART:20250307T090000Z"},
		{time.FixedZone("UTC", 0), "DTSTART:20250307T090000Z"},
	}
	for _, c := range cases {
		start := time.Date(2025, 3, 7, 9, 0, 0, 0, c.loc)
		r, err := NewRRule(ROption{Freq: DAILY, Count: 2, Dtstart: start})
		if err != nil {
			t.Fatal(err)
		}
		if want := c.start + "\nRRULE:FREQ=DAILY;COUNT=2"; r.String() != want {
			t.Errorf("offset %v: RRule String() = %q, want %q", c.loc, r.String(), want)
		}
		set := &Set{}
		set.DTStart(start)
		set.RRule(r)
		set.RDate(time.Date(2025, 3, 20, 9, 0, 0, 0, c.loc))
		set.ExDate(time.Date(2025, 3, 8, 9, 0, 0, 0, c.loc))
		rd := time.Date(2025, 3, 20, 9, 0, 0, 0, c.loc).UTC().Format(DateTimeFormat)
		ex := time.Date(2025, 3, 8, 9, 0, 0, 0, c.loc).UTC().Format(DateTimeFormat)
		want := c.start + "\nRRULE:FREQ=DAILY;COUNT=2\nRDATE:" + rd + "\nEXDATE:" + ex
		if set.String() != want {
			t.Errorf("offset %v: Set String() = %q, want %q", c.loc, set.String(), want)
		}
	}
}

// Documented limit (docs/limitations.md): a compiled zone
// named UTC whose offset changes, used in code with a DTSTART at offset
// zero, is written with Z. Reading that back, even with the definition,
// anchors the rule to the written UTC instant's zone, so summer occurrences
// are an hour off. Parsed text is unaffected: it writes the TZID.
func TestVTimezoneWriteCompiledUTCLimit(t *testing.T) {
	def := vtzText("UTC",
		obsText("STANDARD", "19701025T020000", "+0100", "+0000", "RRULE:FREQ=YEARLY;BYMONTH=10;BYDAY=-1SU"),
		obsText("DAYLIGHT", "19700329T010000", "+0000", "+0100", "RRULE:FREQ=YEARLY;BYMONTH=3;BYDAY=-1SU"))
	loc, err := ParseVTimezone(def)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2025, 1, 6, 9, 0, 0, 0, loc) // +0000
	r, err := NewRRule(ROption{Freq: MONTHLY, Count: 7, Dtstart: start})
	if err != nil {
		t.Fatal(err)
	}
	if want := "DTSTART:20250106T090000Z\nRRULE:FREQ=MONTHLY;COUNT=7"; r.String() != want {
		t.Fatalf("String() = %q, want %q (the documented limit)", r.String(), want)
	}
	back, err := StrToRRuleSet(def + "\n" + r.String())
	if err != nil {
		t.Fatal(err)
	}
	orig, got := r.All(), back.All()
	if len(orig) != 7 || len(got) != 7 {
		t.Fatalf("counts %d and %d", len(orig), len(got))
	}
	// January to March 6 agree; July (+0100 in the definition) is an hour
	// off when read back in UTC.
	if !got[0].Equal(orig[0]) {
		t.Errorf("first occurrence differs: %v and %v", got[0], orig[0])
	}
	if d := got[6].Sub(orig[6]); d != time.Hour {
		t.Errorf("July differs by %v, want the documented 1h", d)
	}
	// Parsed text with the definition writes the TZID, and reads back the
	// same.
	parsed, err := StrToRRuleSet(def + "\nDTSTART;TZID=UTC:20250106T090000\nRRULE:FREQ=MONTHLY;COUNT=7")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(parsed.String(), "DTSTART;TZID=UTC:20250106T090000\n") {
		t.Errorf("parsed String() = %q", parsed.String())
	}
	again, err := StrToRRuleSet(def + "\n" + parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	if !vpInstantsEqual(again.All(), parsed.All()) {
		t.Errorf("parsed round trip differs")
	}
}

// ---------------------------------------------------------------------------
// One pass per parse.

// Text with a VTIMEZONE compiles it once per parse on every entry point,
// and zone-free text never reaches the compiler.
func TestVTimezoneParseCompilesOnce(t *testing.T) {
	skipSlowCompile(t)
	for _, p := range vpModes {
		for _, e := range vpEntryPoints(p) {
			n := countIterators(func() {
				if _, err := e.parse(outlookEvent); err != nil {
					t.Fatal(err)
				}
			})
			// Each compile of the Outlook zone builds two observance
			// iterators; the event's own rule is evaluated by All().
			one := countIterators(func() { _, _ = ParseVTimezone(outlookEastern) })
			ruleOnly := countIterators(func() {
				if _, err := e.parse("DTSTART:20250307T090000Z\nRRULE:FREQ=DAILY;COUNT=3"); err != nil {
					t.Fatal(err)
				}
			})
			if n != one+ruleOnly {
				t.Errorf("%s %s: %d iterators, want %d (one compile) + %d", vpMode(p), e.name, n, one, ruleOnly)
			}
		}
	}
}

// vpOrderResolver records each name and resolves every name starting with
// "Zone" to a fixed zone.
type vpOrderResolver struct{ calls []string }

func (o *vpOrderResolver) ResolveTZID(name string) (*time.Location, error) {
	o.calls = append(o.calls, name)
	if strings.HasPrefix(name, "Zone") {
		return time.FixedZone(name, 3600), nil
	}
	return nil, fmt.Errorf("unknown zone %q", name)
}

// With a zone table installed, undefined names reach the Resolver in the same
// order as without one: distinct names and a quoted name. (An empty TZID
// parameter is rejected before any lookup, with or without a table.)
func TestVTimezoneParseResolverOrder(t *testing.T) {
	undefined := `DTSTART;TZID=Zone B:20250307T090000
RRULE:FREQ=DAILY;COUNT=2
RDATE;TZID=Zone A:20250310T090000
EXDATE;TZID="Zone;Q":20250308T090000
RDATE;TZID=Zone C:20250316T090000`
	want := "Zone B|Zone A|Zone;Q|Zone C"
	for _, lenient := range []bool{false, true} {
		for _, text := range []string{undefined, outlookEastern + "\n" + undefined} {
			o := &vpOrderResolver{}
			if _, err := (Parser{Lenient: lenient, Resolver: o}).RRuleSet(text); err != nil {
				t.Fatalf("lenient=%v: %v", lenient, err)
			}
			if got := strings.Join(o.calls, "|"); got != want {
				t.Errorf("lenient=%v zone=%v: Resolver calls = %q, want %q", lenient, text != undefined, got, want)
			}
		}
	}
}

// The rule entry points keep their one-or-two-line grammar inside a
// component: an event wrapper holding only DTSTART and RRULE parses, and one
// with any other property is rejected, as the same lines without the wrapper
// are. Set parsing ignores the other properties.
func TestVTimezoneParseRulePathOtherProperties(t *testing.T) {
	rule := "DTSTART;TZID=Eastern Standard Time:20250307T090000\nRRULE:FREQ=DAILY;COUNT=3"
	plain := outlookEastern + "\nBEGIN:VEVENT\n" + rule + "\nEND:VEVENT"
	extra := outlookEastern + "\nBEGIN:VEVENT\nUID:1@example.com\nSUMMARY:Standup\n" + rule + "\nEND:VEVENT"
	for _, lenient := range []bool{false, true} {
		p := Parser{Lenient: lenient}
		if _, err := p.RRule(plain); err != nil {
			t.Errorf("lenient=%v: wrapper with DTSTART and RRULE only: %v", lenient, err)
		}
		if _, err := p.RRule(extra); err == nil {
			t.Errorf("lenient=%v: rule path accepted an event with other properties", lenient)
		}
		if _, err := p.ROption(extra, time.UTC); err == nil {
			t.Errorf("lenient=%v: ROption accepted an event with other properties", lenient)
		}
		if _, err := p.RRule("UID:1@example.com\nSUMMARY:Standup\n" + rule); err == nil {
			t.Errorf("lenient=%v: rule path accepted the bare lines", lenient)
		}
		if _, err := p.RRuleSet(extra); err != nil {
			t.Errorf("lenient=%v: set path rejected the event: %v", lenient, err)
		}
	}
}
