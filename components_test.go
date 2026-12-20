package rrule

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// zoneWant describes one expected VTIMEZONE block: the 1-based line number of
// its BEGIN and how many lines it holds, BEGIN and END included.
type zoneWant struct {
	line int
	n    int
}

func TestSplitComponentsNoDelimiter(t *testing.T) {
	cases := map[string][]string{
		"set lines": {
			"DTSTART:20250101T090000Z",
			"RRULE:FREQ=DAILY;COUNT=3",
			"RDATE:20250201T090000Z",
			"EXDATE:20250102T090000Z",
			"COMMENT:hello",
		},
		"x-line":            {"DTSTART:20250101T090000Z", "X-FOO;BAR=1:baz"},
		"value has BEGIN":   {"COMMENT:BEGIN:VEVENT", "DESCRIPTION;X=1:END:VEVENT"},
		"BEGINX and ENDING": {"BEGINX:VEVENT", "ENDING:VEVENT", "BEGIN-X:foo", "END"},
		"malformed":         {"RRULE", "DTSTART:20250101T090000Z", ""},
		"lowercase names":   {"dtstart:20250101T090000Z", "rrule:FREQ=DAILY"},
		"single line":       {"FREQ=DAILY;COUNT=2"},
		"empty":             {""},
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			props, zones, candidate, err := splitComponents(in)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(props) != len(in) || &props[0] != &in[0] {
				t.Fatalf("fast path did not return the input slice itself: %q", props)
			}
			if zones != nil || candidate != "" {
				t.Fatalf("fast path: zones %v, candidate %q", zones, candidate)
			}
		})
	}
	if props, zones, candidate, err := splitComponents(nil); props != nil || zones != nil || candidate != "" || err != nil {
		t.Fatalf("nil input: %v %v %q %v", props, zones, candidate, err)
	}
}

// fastPathLines is six zone-free lines with a lowercase name and a malformed
// line: splitContentLine would allocate on both (an upper-cased name and an
// error), so the allocation test catches a probe that calls it.
var fastPathLines = []string{
	"dtstart;tzid=Europe/Berlin:20250101T090000",
	"RRULE:FREQ=DAILY;COUNT=3",
	"RDATE:20250201T090000",
	"EXDATE:20250102T090000",
	"x-foo:BEGIN:VEVENT",
	"RRULE",
}

func TestSplitComponentsFastPathAllocs(t *testing.T) {
	allocs := testing.AllocsPerRun(1000, func() {
		props, _, _, err := splitComponents(fastPathLines)
		if err != nil || len(props) != len(fastPathLines) {
			t.Fatal("fast path failed")
		}
	})
	if allocs != 0 {
		t.Fatalf("fast path allocates %v times per call, want 0", allocs)
	}
}

func TestIsDelimiter(t *testing.T) {
	yes := []string{
		"BEGIN:VEVENT", "END:VEVENT", "begin:vevent", "Begin:VTimezone", "END:vevent",
		"BEGIN;X-FOO=1:VEVENT", "eNd;x=y:VTODO", "  BEGIN:VEVENT", "BEGIN:", "END;",
	}
	no := []string{
		"", "BEGIN", "END", "BEGINX:VEVENT", "ENDING:VEVENT", "BEGIN-X:VEVENT",
		"COMMENT:BEGIN:VEVENT", "X-BEGIN:VEVENT", "BEGI:VEVENT", "EN:VEVENT",
		"DTSTART:20250101T090000Z", "BEGIN VEVENT",
	}
	for _, s := range yes {
		if !isDelimiter(s) {
			t.Errorf("isDelimiter(%q) = false, want true", s)
		}
	}
	for _, s := range no {
		if isDelimiter(s) {
			t.Errorf("isDelimiter(%q) = true, want false", s)
		}
	}
}

func TestSplitComponents(t *testing.T) {
	vtz := []string{
		"BEGIN:VTIMEZONE",
		"TZID:Foo",
		"BEGIN:STANDARD",
		"DTSTART:19701025T030000",
		"RRULE:FREQ=YEARLY;BYMONTH=10;BYDAY=-1SU",
		"TZOFFSETFROM:+0200",
		"TZOFFSETTO:+0100",
		"END:STANDARD",
		"BEGIN:DAYLIGHT",
		"DTSTART:19700329T020000",
		"RDATE:19710328T020000",
		"TZOFFSETFROM:+0100",
		"TZOFFSETTO:+0200",
		"END:DAYLIGHT",
		"END:VTIMEZONE",
	}
	join := func(parts ...[]string) []string {
		var out []string
		for _, p := range parts {
			out = append(out, p...)
		}
		return out
	}
	set := []string{"DTSTART;TZID=Foo:20250101T090000", "RRULE:FREQ=DAILY;COUNT=2"}
	vevent := join([]string{"BEGIN:VEVENT"}, set, []string{"END:VEVENT"})

	// Nine levels of balanced X- components holding only COMMENT lines.
	var deep []string
	deep = append(deep, "BEGIN:VEVENT", "DTSTART:20250101T090000Z")
	for i := 0; i < 9; i++ {
		deep = append(deep, "BEGIN:X-LEVEL", "COMMENT:in")
	}
	for i := 0; i < 9; i++ {
		deep = append(deep, "END:X-LEVEL")
	}
	deep = append(deep, "RRULE:FREQ=DAILY", "END:VEVENT")

	tests := []struct {
		name      string
		in        []string
		props     []string
		candidate string
		zones     []zoneWant
		errs      []string // substrings the error must contain; nil means no error
	}{
		{
			name: "one VEVENT", in: vevent,
			props: set, candidate: "VEVENT",
		},
		{
			name:  "VTODO and VJOURNAL",
			in:    []string{"BEGIN:VTODO", "DTSTART:20250101T090000Z", "END:VTODO"},
			props: []string{"DTSTART:20250101T090000Z"}, candidate: "VTODO",
		},
		{
			name:  "VJOURNAL",
			in:    []string{"BEGIN:VJOURNAL", "DTSTART:20250101T090000Z", "END:VJOURNAL"},
			props: []string{"DTSTART:20250101T090000Z"}, candidate: "VJOURNAL",
		},
		{
			name: "VCALENDAR > VEVENT ignores VERSION and PRODID",
			in: join([]string{"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//x//y//EN"},
				vevent, []string{"CALSCALE:GREGORIAN", "END:VCALENDAR"}),
			props: set, candidate: "VEVENT",
		},
		{
			name: "VCALENDAR own properties",
			in: join([]string{"BEGIN:VCALENDAR", "VERSION:2.0"}, set,
				[]string{"END:VCALENDAR"}),
			props:     join([]string{"VERSION:2.0"}, set),
			candidate: "VCALENDAR",
		},
		{
			name: "VCALENDAR with only a VTIMEZONE",
			in: join([]string{"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:p"}, vtz,
				[]string{"END:VCALENDAR"}),
			props:     []string{"VERSION:2.0", "PRODID:p"},
			candidate: "VCALENDAR",
			zones:     []zoneWant{{4, len(vtz)}},
		},
		{
			name: "VALARM lines are skipped",
			in: []string{"BEGIN:VEVENT", "DTSTART:20250101T090000Z",
				"BEGIN:VALARM", "TRIGGER:-PT15M", "ACTION:DISPLAY", "DTSTART:19990101T000000Z",
				"END:VALARM", "RRULE:FREQ=DAILY", "END:VEVENT"},
			props:     []string{"DTSTART:20250101T090000Z", "RRULE:FREQ=DAILY"},
			candidate: "VEVENT",
		},
		{
			name:  "VTIMEZONE before and after the VEVENT",
			in:    join(vtz, vevent, vtz),
			props: set, candidate: "VEVENT",
			zones: []zoneWant{{1, len(vtz)}, {len(vtz) + len(vevent) + 1, len(vtz)}},
		},
		{
			name: "VTIMEZONE inside VCALENDAR beside VEVENT",
			in: join([]string{"BEGIN:VCALENDAR", "VERSION:2.0"}, vtz, vevent,
				[]string{"END:VCALENDAR"}),
			props: set, candidate: "VEVENT",
			zones: []zoneWant{{3, len(vtz)}},
		},
		{
			name:  "misread example: bare lines after a VTIMEZONE",
			in:    join(vtz, set),
			props: set, candidate: "",
			zones: []zoneWant{{1, len(vtz)}},
		},
		{
			name:  "bare lines before a VTIMEZONE",
			in:    join(set, vtz),
			props: set, candidate: "",
			zones: []zoneWant{{3, len(vtz)}},
		},
		{
			name: "mixed-case delimiters",
			in: []string{"begin:vevent", "DTSTART:20250101T090000Z", "END:vevent",
				"Begin:VTimezone", "TZID:Foo", "begin:Standard", "DTSTART:19700101T000000",
				"end:STANDARD", "End:vtimezone"},
			props: []string{"DTSTART:20250101T090000Z"}, candidate: "VEVENT",
			zones: []zoneWant{{4, 6}},
		},
		{
			name: "delimiter with parameters",
			in: []string{"BEGIN;X-FOO=1:VEVENT", "DTSTART:20250101T090000Z",
				`END;X-BAR="a:b":VEVENT`},
			props: []string{"DTSTART:20250101T090000Z"}, candidate: "VEVENT",
		},
		{
			name:      "deep zone-free nesting",
			in:        deep,
			props:     []string{"DTSTART:20250101T090000Z", "RRULE:FREQ=DAILY"},
			candidate: "VEVENT",
		},
		{
			name:  "blank lines outside the event are dropped",
			in:    join([]string{""}, vevent, []string{"", "  "}),
			props: set, candidate: "VEVENT",
		},
		{
			name:  "only a skipped component",
			in:    []string{"BEGIN:X-THING", "DTSTART:20250101T090000Z", "END:X-THING"},
			props: []string{}, candidate: "",
		},

		// Structural errors.
		{
			name: "END with no BEGIN",
			in:   []string{"DTSTART:20250101T090000Z", "END:VEVENT"},
			errs: []string{"unmatched END:VEVENT at line 2"},
		},
		{
			name: "BEGIN never closed",
			in:   []string{"BEGIN:VEVENT", "DTSTART:20250101T090000Z"},
			errs: []string{"unbalanced", "BEGIN:VEVENT at line 1"},
		},
		{
			name: "mismatched names",
			in:   []string{"BEGIN:VEVENT", "DTSTART:20250101T090000Z", "END:VTODO"},
			errs: []string{"END:VTODO at line 3", "BEGIN:VEVENT at line 1"},
		},
		{
			name: "two VEVENTs",
			in:   join(vevent, vevent),
			errs: []string{"more than one candidate component", "BEGIN:VEVENT at line 1", "BEGIN:VEVENT at line 5"},
		},
		{
			name: "VEVENT and VTODO",
			in:   join(vevent, []string{"BEGIN:VTODO", "END:VTODO"}),
			errs: []string{"more than one candidate component", "BEGIN:VEVENT at line 1", "BEGIN:VTODO at line 5"},
		},
		{
			name: "two VCALENDARs",
			in: []string{"BEGIN:VCALENDAR", "VERSION:2.0", "END:VCALENDAR",
				"BEGIN:VCALENDAR", "END:VCALENDAR"},
			errs: []string{"more than one candidate component", "BEGIN:VCALENDAR at line 1", "BEGIN:VCALENDAR at line 4"},
		},
		{
			name: "bare DTSTART beside a VEVENT",
			in:   join([]string{"BEGIN:VEVENT", "RRULE:FREQ=DAILY", "END:VEVENT"}, []string{"DTSTART:20250101T090000Z"}),
			errs: []string{"more than one candidate component", "line 4", "BEGIN:VEVENT at line 1"},
		},
		{
			name: "bare properties beside a VCALENDAR",
			in:   []string{"DTSTART:20250101T090000Z", "BEGIN:VCALENDAR", "VERSION:2.0", "END:VCALENDAR"},
			errs: []string{"more than one candidate component", "line 1", "BEGIN:VCALENDAR at line 2"},
		},
		{
			name: "VCALENDAR own RRULE beside a VEVENT",
			in: join([]string{"BEGIN:VCALENDAR", "VERSION:2.0", "rrule:FREQ=DAILY"},
				vevent, []string{"END:VCALENDAR"}),
			errs: []string{"more than one candidate component", "RRULE at line 3", "BEGIN:VCALENDAR at line 1", "BEGIN:VEVENT at line 4"},
		},
		{
			name: "BEGIN with no component name",
			in:   []string{"BEGIN:", "END:"},
			errs: []string{"BEGIN at line 1 has no component name"},
		},

		// Inside a VTIMEZONE.
		{
			name: "VALARM inside a VTIMEZONE",
			in: []string{"BEGIN:VTIMEZONE", "TZID:Foo", "BEGIN:VALARM", "END:VALARM",
				"END:VTIMEZONE"},
			errs: []string{"BEGIN:VALARM at line 3", "BEGIN:VTIMEZONE at line 1"},
		},
		{
			name: "STANDARD inside a STANDARD",
			in: []string{"BEGIN:VTIMEZONE", "TZID:Foo", "BEGIN:STANDARD",
				"BEGIN:STANDARD", "END:STANDARD", "END:STANDARD", "END:VTIMEZONE"},
			errs: []string{"BEGIN:STANDARD at line 4", "BEGIN:STANDARD at line 3"},
		},
		{
			name: "X- component inside a VTIMEZONE",
			in: []string{"BEGIN:VTIMEZONE", "TZID:Foo", "BEGIN:X-OBS", "END:X-OBS",
				"END:VTIMEZONE"},
			errs: []string{"BEGIN:X-OBS at line 3", "BEGIN:VTIMEZONE at line 1"},
		},
		{
			// RFC 5545 places a VTIMEZONE in a VCALENDAR (or, for this
			// library, at top level). Inside a VEVENT it is the library's
			// choice to reject it rather than skip it.
			name: "VTIMEZONE inside a VEVENT",
			in: join([]string{"BEGIN:VEVENT", "DTSTART:20250101T090000Z"}, vtz,
				[]string{"END:VEVENT"}),
			errs: []string{"BEGIN:VTIMEZONE at line 3", "BEGIN:VEVENT at line 1"},
		},
		{
			name: "VTIMEZONE inside a VTIMEZONE",
			in:   []string{"BEGIN:VTIMEZONE", "BEGIN:VTIMEZONE", "END:VTIMEZONE", "END:VTIMEZONE"},
			errs: []string{"BEGIN:VTIMEZONE at line 2", "BEGIN:VTIMEZONE at line 1"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			props, zones, candidate, err := splitComponents(tc.in)
			if tc.errs != nil {
				if err == nil {
					t.Fatalf("want error containing %q, got props %q", tc.errs, props)
				}
				for _, s := range tc.errs {
					if !strings.Contains(err.Error(), s) {
						t.Errorf("error %q does not contain %q", err, s)
					}
				}
				if !strings.HasPrefix(err.Error(), "components: ") {
					t.Errorf("error %q lacks the components: prefix", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(props, tc.props) && !(len(props) == 0 && len(tc.props) == 0) {
				t.Errorf("props = %q, want %q", props, tc.props)
			}
			if candidate != tc.candidate {
				t.Errorf("candidate = %q, want %q", candidate, tc.candidate)
			}
			if len(zones) != len(tc.zones) {
				t.Fatalf("got %d zones, want %d", len(zones), len(tc.zones))
			}
			for i, z := range zones {
				w := tc.zones[i]
				if z.line != w.line || len(z.lines) != w.n {
					t.Errorf("zone %d: line %d, %d lines; want line %d, %d lines", i, z.line, len(z.lines), w.line, w.n)
				}
				if !strings.EqualFold(z.lines[0], tc.in[w.line-1]) || !isDelimiter(z.lines[len(z.lines)-1]) {
					t.Errorf("zone %d does not run from its BEGIN to its END: %q", i, z.lines)
				}
			}
			// No line of a VTIMEZONE may reach props.
			for _, z := range zones {
				for _, zl := range z.lines {
					for _, p := range props {
						if p == zl && !containsString(tc.props, p) {
							t.Errorf("zone line %q reached props", p)
						}
					}
				}
			}
		})
	}
}

func containsString(ss []string, s string) bool {
	for _, x := range ss {
		if x == s {
			return true
		}
	}
	return false
}

// TestIsDelimiterAgreesWithSplitContentLine pins the probe to the parser's own
// reading of a line: isDelimiter reports true exactly when splitContentLine
// reads the name BEGIN or END. The cases cover leading white space beyond
// ASCII, a non-ASCII first byte and CR residue.
func TestIsDelimiterAgreesWithSplitContentLine(t *testing.T) {
	lines := []string{
		"BEGIN:VEVENT", " BEGIN:VEVENT", "\tEND:VEVENT", "\u00a0BEGIN:VEVENT",
		"\u2003END:VEVENT", "\u3000BEGIN:VTIMEZONE", "\u0250BEGIN:VEVENT",
		"ÉND:VEVENT", "BEGIN:VEVENT\r", "END:VEVENT\r", "\rBEGIN:VEVENT",
		"BEGIN\r:VEVENT", "beGIN;X=\"a:b\":VEVENT", "BEGIN;X=\"unterminated:VEVENT",
	}
	for _, line := range lines {
		name, _, err := splitContentLine(line)
		want := err == nil && (name == "BEGIN" || name == "END")
		if got := isDelimiter(line); got != want {
			t.Errorf("isDelimiter(%q) = %v, splitContentLine gives name %q, err %v", line, got, name, err)
		}
	}
}

// A component name longer than an unfolded VTIMEZONE line is an error found
// before the name is copied, and the error does not repeat the name.
func TestSplitComponentsLongName(t *testing.T) {
	long := strings.Repeat("x", maxZoneLine+1)
	for _, text := range []string{
		"BEGIN:" + long + "\nEND:" + long,
		"BEGIN:VEVENT\nEND:" + long,
	} {
		_, _, _, err := splitComponents(strings.Split(text, "\n"))
		if err == nil || !strings.Contains(err.Error(), "component name longer than") {
			msg := fmt.Sprint(err)
			if len(msg) > 120 {
				msg = msg[:120] + "..."
			}
			t.Fatalf("got %s, want a component-name length error", msg)
		}
		if len(err.Error()) > 200 {
			t.Errorf("error repeats the name: %d bytes", len(err.Error()))
		}
	}
	// A name at the limit is read as before.
	name := "X-" + strings.Repeat("A", maxZoneLine-2)
	if _, _, _, err := splitComponents([]string{"BEGIN:VEVENT", "BEGIN:" + name, "END:" + name, "END:VEVENT"}); err != nil {
		t.Errorf("name at the limit: %v", err)
	}
}

// The VTIMEZONE count limit is enforced as the components are read, so text
// with many VTIMEZONEs is rejected without collecting them all.
func TestSplitComponentsZoneCount(t *testing.T) {
	var lines []string
	for i := 0; i < 10*maxVTimezones; i++ {
		lines = append(lines, "BEGIN:VTIMEZONE", "TZID:Z", "END:VTIMEZONE")
	}
	_, zones, _, err := splitComponents(lines)
	want := "VTIMEZONE (line 193): more than 64 VTIMEZONE components in one text (limit: VTIMEZONE components per parse)"
	if err == nil || err.Error() != want {
		t.Fatalf("got %v, want %q", err, want)
	}
	if zones != nil {
		t.Errorf("zones returned with the error: %d", len(zones))
	}
	// Exactly the limit is read.
	if _, zones, _, err := splitComponents(lines[:3*maxVTimezones]); err != nil || len(zones) != maxVTimezones {
		t.Errorf("at the limit: %d zones, %v", len(zones), err)
	}
}

// Inside a VTIMEZONE the size limits apply as the lines are read: a long line,
// or many short delimiters, is rejected before the zone is collected and
// without folding the case of every delimiter.
func TestSplitComponentsZoneSize(t *testing.T) {
	long := "BEGIN:" + strings.Repeat("x", maxZoneLine+1)
	_, _, _, err := splitComponents([]string{"BEGIN:VTIMEZONE", long, "END:VTIMEZONE"})
	if err == nil || !strings.HasPrefix(err.Error(), "VTIMEZONE (line 1): line 2 is") || len(err.Error()) > 200 {
		t.Errorf("long delimiter: got %.120v", err)
	}
	lines := []string{"BEGIN:VTIMEZONE"}
	for i := 0; i < 50000; i++ {
		lines = append(lines, "BEGIN:standard", "END:standard")
	}
	lines = append(lines, "END:VTIMEZONE")
	var serr error
	allocs := testing.AllocsPerRun(1, func() { _, _, _, serr = splitComponents(lines) })
	if serr == nil || !strings.Contains(serr.Error(), "per VTIMEZONE") {
		t.Fatalf("many delimiters: got %v", serr)
	}
	// Up to the 256 KiB limit the folded names number about 37,000; without
	// the limit all 100,000 would be folded.
	if allocs > 50000 {
		t.Errorf("many delimiters: %.0f allocations before the size error", allocs)
	}
}

// ParseVTimezone's error for a property outside every component quotes a
// bounded excerpt.
func TestParseVTimezoneBareExcerpt(t *testing.T) {
	text := "BEGIN:VTIMEZONE\nTZID:X\nBEGIN:STANDARD\nDTSTART:19700101T000000\nTZOFFSETFROM:+0000\nTZOFFSETTO:+0000\nEND:STANDARD\nEND:VTIMEZONE\nCOMMENT:" + strings.Repeat("y", 100000)
	_, err := ParseVTimezone(text)
	if err == nil || !strings.Contains(err.Error(), "outside every component") || len(err.Error()) > 300 {
		t.Errorf("got %.200v", err)
	}
}

// Component names are matched without copying: many lower-case nested
// components in an event cost no allocation per delimiter.
func TestSplitComponentsNamesNotCopied(t *testing.T) {
	lines := []string{"BEGIN:VEVENT", "DTSTART:20250101T000000Z", "RRULE:FREQ=DAILY;COUNT=1"}
	for i := 0; i < 20000; i++ {
		lines = append(lines, "BEGIN:valarm", "END:Valarm", "BEGIN:x-thing", "END:X-THING")
	}
	lines = append(lines, "END:vevent")
	var err error
	allocs := testing.AllocsPerRun(1, func() { _, _, _, err = splitComponents(lines) })
	if err != nil {
		t.Fatal(err)
	}
	if allocs > 100 {
		t.Errorf("%.0f allocations for 80,000 delimiters", allocs)
	}
	// Names still match without regard to ASCII case, and only ASCII case.
	for _, tc := range []struct {
		lines []string
		ok    bool
	}{
		{[]string{"BEGIN:VEVENT", "BEGIN:x-Thing", "END:X-tHING", "END:vEvent"}, true},
		{[]string{"BEGIN:VEVENT", "BEGIN:X-\u0131", "END:X-I", "END:VEVENT"}, false},
	} {
		_, _, _, err := splitComponents(tc.lines)
		if (err == nil) != tc.ok {
			t.Errorf("%q: err = %v, want ok=%v", tc.lines, err, tc.ok)
		}
	}
}

// Calendar properties are probed for rule names without copying them.
func TestSplitComponentsCalendarPropsNotCopied(t *testing.T) {
	lines := []string{"BEGIN:VCALENDAR"}
	for i := 0; i < 20000; i++ {
		lines = append(lines, "x-prop:value", "prodid:-//x//y")
	}
	lines = append(lines, "dtstart:20250101T000000Z", "rrule:FREQ=DAILY;COUNT=1", "END:VCALENDAR")
	var cand string
	var err error
	allocs := testing.AllocsPerRun(1, func() { _, _, cand, err = splitComponents(lines) })
	if err != nil || cand != "VCALENDAR" {
		t.Fatalf("candidate %q, err %v", cand, err)
	}
	// The property slice grows by doubling; a copy per line would add 40,000.
	if allocs > 200 {
		t.Errorf("%.0f allocations for 40,000 calendar properties", allocs)
	}
	for _, tc := range []struct {
		line, want string
		ok         bool
	}{
		{"rrule:FREQ=DAILY", "RRULE", true},
		{" DtStart;TZID=X:20250101T000000", "DTSTART", true},
		{"RDATEX:1", "", false},
		{"EXDATE", "", false},
	} {
		got, ok := isRuleProperty(tc.line)
		if got != tc.want || ok != tc.ok {
			t.Errorf("isRuleProperty(%q) = %q, %v; want %q, %v", tc.line, got, ok, tc.want, tc.ok)
		}
	}
}

// isRuleProperty's name probe agrees with splitContentLine.
func TestIsRulePropertyAgreesWithSplitContentLine(t *testing.T) {
	for _, line := range []string{
		"RRULE:FREQ=DAILY", "rrule;X=1:FREQ=DAILY", " RRULE:x", "\u00a0RDATE:1", "\u2003EXDATE:1",
		"RRULE", "RRULE FREQ=DAILY", "RRULEX:1", "RRUL:1", "DTSTART\r:1", "\rDTSTART:1",
		"EXRULE;A=\"b:c\":FREQ=DAILY", "ÉXDATE:1", "dtstart:20250101", "RDATE=:1", "",
	} {
		name, _, err := splitContentLine(line)
		want := ""
		if err == nil {
			switch name {
			case "DTSTART", "RRULE", "EXRULE", "RDATE", "EXDATE":
				want = name
			}
		}
		if got, ok := isRuleProperty(line); got != want || ok != (want != "") {
			t.Errorf("isRuleProperty(%q) = %q, %v; splitContentLine gives %q, %v", line, got, ok, name, err)
		}
	}
}
