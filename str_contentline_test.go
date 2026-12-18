// 2017-2022, Teambition. All rights reserved.

package rrule

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

// Content-line tolerances (RFC 5545 sections 2 and 3.1): line endings,
// folding, case, unknown parameters and quoted values, through every parse
// entry point and in both parser modes.

var contentLineModes = []struct {
	name string
	p    Parser
}{
	{"default", Parser{}},
	{"lenient", Parser{Lenient: true}},
}

// setResult is what a parsed set is compared on: its text and its first
// occurrences.
type setResult struct {
	text string
	occ  []time.Time
}

func clFirstN(next Next, n int) []time.Time {
	var out []time.Time
	for len(out) < n {
		t, ok := next()
		if !ok {
			break
		}
		out = append(out, t)
	}
	return out
}

func parseSetResult(t *testing.T, p Parser, text string) setResult {
	t.Helper()
	set, err := p.RRuleSet(text)
	if err != nil {
		t.Fatalf("RRuleSet(%q): %v", text, err)
	}
	return setResult{set.String(), clFirstN(set.Iterator(), 20)}
}

func parseLinesResult(t *testing.T, p Parser, lines []string) setResult {
	t.Helper()
	set, err := p.RRuleSetFromLines(lines, time.UTC)
	if err != nil {
		t.Fatalf("RRuleSetFromLines(%q): %v", lines, err)
	}
	return setResult{set.String(), clFirstN(set.Iterator(), 20)}
}

func assertSameSet(t *testing.T, got, want setResult, label string) {
	t.Helper()
	if got.text != want.text {
		t.Errorf("%s: String() = %q, want %q", label, got.text, want.text)
	}
	if !reflect.DeepEqual(got.occ, want.occ) {
		t.Errorf("%s: occurrences = %v, want %v", label, got.occ, want.occ)
	}
	if len(want.occ) == 0 {
		t.Errorf("%s: reference has no occurrences; the comparison is vacuous", label)
	}
}

// TestContentLineSets parses each variant as a set, through RRuleSet and
// RRuleSetFromLines, and compares it with the plain LF, upper-case form.
func TestContentLineSets(t *testing.T) {
	cases := []struct {
		name, plain, variant string
	}{
		// Spec story 1.
		{"crlf", "DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=2",
			"DTSTART:20260101T090000Z\r\nRRULE:FREQ=DAILY;COUNT=2\r\n"},
		{"fold-crlf-space", "DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=2",
			"DTSTART:20260101T090000Z\r\nRRULE:FREQ=DAILY;\r\n COUNT=2\r\n"},
		{"lower-case", "DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=2",
			"dtstart:20260101t090000z\nrrule:freq=daily;count=2"},
		{"x-param", "DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=2",
			"DTSTART;X-FOO=bar:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=2"},
		{"quoted-tzid", "DTSTART;TZID=America/New_York:20260101T090000\nRRULE:FREQ=DAILY;COUNT=2",
			"DTSTART;TZID=\"America/New_York\":20260101T090000\nRRULE:FREQ=DAILY;COUNT=2"},

		// Line endings.
		{"bare-cr", "DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=2",
			"DTSTART:20260101T090000Z\rRRULE:FREQ=DAILY;COUNT=2\r"},
		{"mixed-endings", "DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=2\nEXDATE:20260102T090000Z",
			"DTSTART:20260101T090000Z\r\nRRULE:FREQ=DAILY;COUNT=2\nEXDATE:20260102T090000Z\r\n"},

		// Folds: any line break followed by one space or tab.
		{"fold-lf-space", "DTSTART:20260101T090000Z\nRRULE:FREQ=WEEKLY;BYDAY=MO,WE;COUNT=4",
			"DTSTART:20260101T090000Z\nRRULE:FREQ=WEEKLY;BYDAY=MO,\n WE;COUNT=4"},
		{"fold-cr-tab", "DTSTART:20260101T090000Z\nRRULE:FREQ=WEEKLY;BYDAY=MO,WE;COUNT=4",
			"DTSTART:20260101T090000Z\rRRULE:FREQ=WEEKLY;BYDAY=MO,\r\tWE;COUNT=4"},
		{"fold-in-tzid", "DTSTART;TZID=America/New_York:20260101T090000\nRRULE:FREQ=DAILY;COUNT=2",
			"DTSTART;TZID=America/New_\r\n York:20260101T090000\r\nRRULE:FREQ=DAILY;COUNT=2"},
		{"fold-after-name", "DTSTART;TZID=America/New_York:20260101T090000\nRRULE:FREQ=DAILY;COUNT=2",
			"DTSTART\r\n ;TZID=America/New_York:20260101T090000\r\nRRULE:FREQ=DAILY;COUNT=2"},
		{"fold-utf8-split", "DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=2",
			"DTSTART;X-NAME=\"Caf\xc3\r\n \xa9\":20260101T090000Z\r\nRRULE:FREQ=DAILY;COUNT=2"},

		// Case of enumerated values and parameter names.
		{"wkst-byday-lower", "DTSTART:20260101T090000Z\nRRULE:FREQ=MONTHLY;WKST=SU;BYDAY=-1SU;COUNT=3",
			"DTSTART:20260101T090000Z\nRRULE:freq=monthly;wkst=su;byday=-1su;count=3"},
		{"tzid-param-lower", "DTSTART;TZID=America/New_York:20260101T090000\nRRULE:FREQ=DAILY;COUNT=2",
			"DTSTART;tzid=America/New_York:20260101T090000\nRRULE:FREQ=DAILY;COUNT=2"},
		{"value-date-lower", "DTSTART;VALUE=DATE:20260101\nRRULE:FREQ=DAILY;COUNT=3",
			"DTSTART;value=date:20260101\nRRULE:FREQ=DAILY;COUNT=3"},

		// Parameters.
		{"unknown-params-everywhere",
			"DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=3\nRDATE:20260110T090000Z\nEXDATE:20260102T090000Z",
			"DTSTART;FOO=bar:20260101T090000Z\nRRULE;X-A=b:FREQ=DAILY;COUNT=3\nRDATE;X-B=c;FOO=d:20260110T090000Z\nEXDATE;LANGUAGE=en:20260102T090000Z"},
		{"quoted-x-param", "DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=2",
			"DTSTART;X-A=\"a;b:c,d\":20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=2"},
		{"repeated-tzid", "DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=2\nRDATE;TZID=UTC:20260110T090000",
			"DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=2\nRDATE;TZID=UTC;TZID=UTC:20260110T090000"},

		// Indented lines and trailing whitespace.
		{"indented-rrule-after-dtstart", "DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=2",
			"DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;\n\tCOUNT=2"},
		{"trailing-space", "DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=2",
			"DTSTART:20260101T090000Z \nRRULE:FREQ=DAILY;COUNT=2 "},
	}
	for _, c := range cases {
		for _, m := range contentLineModes {
			t.Run(c.name+"/"+m.name, func(t *testing.T) {
				want := parseSetResult(t, m.p, c.plain)
				assertSameSet(t, parseSetResult(t, m.p, c.variant), want, "RRuleSet")
				// A trailing line ending would leave an empty element, which
				// RRuleSetFromLines rejects as it always has.
				lines := strings.Split(strings.TrimRight(c.variant, "\r\n"), "\n")
				assertSameSet(t, parseLinesResult(t, m.p, lines), want, "RRuleSetFromLines")
			})
		}
	}
}

// TestContentLineFoldKeepsSecondSpace: a fold removes one whitespace
// character; a second one stays in the value.
func TestContentLineFoldKeepsSecondSpace(t *testing.T) {
	for _, m := range contentLineModes {
		_, err := m.p.RRuleSet("DTSTART:20260101T090000Z\r\nRRULE:FREQ=DAILY;COUNT=\r\n  2")
		if err == nil {
			t.Errorf("%s: a fold followed by two spaces parsed; the second space must stay in the value", m.name)
		}
		if _, err := m.p.RRuleSet("DTSTART:20260101T090000Z\r\nRRULE:FREQ=DAILY;COUNT=\r\n 2"); err != nil {
			t.Errorf("%s: single-space fold: %v", m.name, err)
		}
	}
}

// TestContentLineFromLinesContinuation: an element of RRuleSetFromLines that
// starts with a space or tab continues the previous element; an element with
// embedded line breaks is split.
func TestContentLineFromLinesContinuation(t *testing.T) {
	plain := []string{"DTSTART:20260101T090000Z", "RRULE:FREQ=WEEKLY;BYDAY=MO,WE;COUNT=4"}
	variants := [][]string{
		{"DTSTART:20260101T090000Z", "RRULE:FREQ=WEEKLY;BYDAY=MO,", " WE;COUNT=4"},
		{"DTSTART:20260101T090000Z", "RRULE:FREQ=WEEKLY;BYDAY=MO,", "\tWE;COUNT=4"},
		{"DTSTART:20260101T090000Z\r\nRRULE:FREQ=WEEKLY;BYDAY=MO,WE;COUNT=4\r\n"},
		{"DTSTART:20260101T090000Z\r\n", "RRULE:FREQ=WEEKLY;BYDAY=MO,\r\n WE;COUNT=4"},
	}
	for _, m := range contentLineModes {
		want := parseLinesResult(t, m.p, plain)
		for i, v := range variants {
			assertSameSet(t, parseLinesResult(t, m.p, v), want, m.name+" variant "+string(rune('0'+i)))
		}
	}
}

// TestContentLineRuleEntryPoints covers the rule-only entry points: ROption
// (one and two lines), RRule and the StrTo* wrappers of Parser{}.
func TestContentLineRuleEntryPoints(t *testing.T) {
	cases := []struct{ name, plain, variant string }{
		{"lower-bare", "FREQ=DAILY;COUNT=2;DTSTART=20260101T090000Z", "freq=daily;count=2;dtstart=20260101t090000z"},
		{"lower-prefixed", "RRULE:FREQ=DAILY;COUNT=2;DTSTART=20260101T090000Z", "rrule:freq=daily;count=2;dtstart=20260101t090000z"},
		{"trailing-crlf", "FREQ=DAILY;COUNT=2;DTSTART=20260101T090000Z", "FREQ=DAILY;COUNT=2;DTSTART=20260101T090000Z\r\n"},
		{"rrule-param", "RRULE:FREQ=DAILY;COUNT=2;DTSTART=20260101T090000Z", "RRULE;X-A=1:FREQ=DAILY;COUNT=2;DTSTART=20260101T090000Z"},
		{"two-line-crlf", "DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=2",
			"DTSTART:20260101T090000Z\r\nRRULE:FREQ=DAILY;COUNT=2\r\n"},
		{"two-line-folded", "DTSTART;TZID=America/New_York:20260101T090000\nRRULE:FREQ=DAILY;COUNT=2",
			"DTSTART;TZID=\"America/New_York\";X-A=b:20260101T090000\r\nrrule:freq=daily;\r\n count=2"},
		{"two-line-lower-date", "DTSTART;VALUE=DATE:20260101\nRRULE:FREQ=DAILY;COUNT=2",
			"dtstart;value=date:20260101\nrrule:freq=daily;count=2"},
		{"fold-in-value", "FREQ=WEEKLY;BYDAY=MO,WE;COUNT=4;DTSTART=20260101T090000Z",
			"FREQ=WEEKLY;BYDAY=MO,\r\n WE;COUNT=4;DTSTART=20260101T090000Z"},
	}
	for _, c := range cases {
		for _, m := range contentLineModes {
			t.Run(c.name+"/"+m.name, func(t *testing.T) {
				wantOpt, err := m.p.ROption(c.plain, time.UTC)
				if err != nil {
					t.Fatalf("ROption(plain %q): %v", c.plain, err)
				}
				gotOpt, err := m.p.ROption(c.variant, time.UTC)
				if err != nil {
					t.Fatalf("ROption(%q): %v", c.variant, err)
				}
				if gotOpt.String() != wantOpt.String() {
					t.Errorf("ROption String() = %q, want %q", gotOpt.String(), wantOpt.String())
				}
				wantR, err := m.p.RRule(c.plain)
				if err != nil {
					t.Fatalf("RRule(plain): %v", err)
				}
				gotR, err := m.p.RRule(c.variant)
				if err != nil {
					t.Fatalf("RRule(%q): %v", c.variant, err)
				}
				if w, g := clFirstN(wantR.Iterator(), 10), clFirstN(gotR.Iterator(), 10); !reflect.DeepEqual(g, w) || len(w) == 0 {
					t.Errorf("RRule occurrences = %v, want %v", g, w)
				}
			})
		}
		// The StrTo* functions delegate to Parser{}.
		if _, err := StrToRRule(c.variant); err != nil {
			t.Errorf("%s: StrToRRule: %v", c.name, err)
		}
		if _, err := StrToROption(c.variant); err != nil {
			t.Errorf("%s: StrToROption: %v", c.name, err)
		}
		if _, err := StrToROptionInLocation(c.variant, time.UTC); err != nil {
			t.Errorf("%s: StrToROptionInLocation: %v", c.name, err)
		}
	}
}

// TestContentLineHelpers covers StrToDtStart, StrToDates and StrToDatesInLoc.
func TestContentLineHelpers(t *testing.T) {
	ny, _ := time.LoadLocation("America/New_York")
	dt := []struct {
		in   string
		want time.Time
	}{
		{"TZID=\"America/New_York\":20260101T090000", time.Date(2026, 1, 1, 9, 0, 0, 0, ny)},
		{"tzid=America/New_York:20260101T090000", time.Date(2026, 1, 1, 9, 0, 0, 0, ny)},
		{"X-FOO=bar:20260101T090000Z", time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)},
		{"20260101t090000z", time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)},
		{"20260101T090000Z\r\n", time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)},
		// Folds inside the value or a parameter, after CRLF, LF or CR.
		{"TZID=America/New_\r\n York:20260101T090000", time.Date(2026, 1, 1, 9, 0, 0, 0, ny)},
		{"TZID=America/New_\n\tYork:20260101T090000", time.Date(2026, 1, 1, 9, 0, 0, 0, ny)},
		{"TZID=America/New_\r York:20260101T090000", time.Date(2026, 1, 1, 9, 0, 0, 0, ny)},
		{"20260101T09\r\n 0000Z", time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)},
	}
	for _, c := range dt {
		got, err := StrToDtStart(c.in, time.UTC)
		if err != nil || !got.Equal(c.want) || got.Location().String() != c.want.Location().String() {
			t.Errorf("StrToDtStart(%q) = %v, %v; want %v", c.in, got, err, c.want)
		}
	}
	dates := []struct {
		in   string
		want []time.Time
	}{
		{"TZID=\"America/New_York\";X-A=b:20260101T090000,20260102T090000",
			[]time.Time{time.Date(2026, 1, 1, 9, 0, 0, 0, ny), time.Date(2026, 1, 2, 9, 0, 0, 0, ny)}},
		{"value=date-time:20260101t090000z", []time.Time{time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)}},
		{"VALUE=DATE:20260101\r\n", []time.Time{time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}},
		{"TZID=America/New_\r\n York:20260101T090000,\n 20260102T090000",
			[]time.Time{time.Date(2026, 1, 1, 9, 0, 0, 0, ny), time.Date(2026, 1, 2, 9, 0, 0, 0, ny)}},
		{"VALUE=DA\r\tTE:20260101", []time.Time{time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}},
	}
	for _, c := range dates {
		for _, f := range []func(string) ([]time.Time, error){
			StrToDates,
			func(s string) ([]time.Time, error) { return StrToDatesInLoc(s, time.UTC) },
		} {
			got, err := f(c.in)
			if err != nil || len(got) != len(c.want) {
				t.Errorf("StrToDates(%q) = %v, %v; want %v", c.in, got, err, c.want)
				continue
			}
			for i := range got {
				if !got[i].Equal(c.want[i]) {
					t.Errorf("StrToDates(%q)[%d] = %v, want %v", c.in, i, got[i], c.want[i])
				}
			}
		}
	}
}

// TestContentLineStillRejected: input the RFC does not allow, or that the
// library cannot honour, still fails, with v1.11.1's text where it had one.
// A VALUE other than DATE or DATE-TIME has a new text,
// which names the property and the value as written.
func TestContentLineStillRejected(t *testing.T) {
	exact := []struct{ in, err string }{
		{"DTSTART:20260101T090000Z\n\nRRULE:FREQ=DAILY", "bad format "},
		{"DTSTART:20260101T090000Z\nFOO", "bad format FOO"},
		{"DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;FOO=1", `invalid RRULE line "RRULE:FREQ=DAILY;FOO=1": unknown RRULE property: FOO`},
		{"DTSTART;VALUE=PERIOD:20260101T090000Z\nRRULE:FREQ=DAILY", "DTSTART: unsupported VALUE=PERIOD"},
		// RDATE accepts VALUE=PERIOD since kentonium3/rrule-go#56; EXDATE
		// does not (RFC 5545 section 3.8.5.1).
		{"DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY\nEXDATE;VALUE=PERIOD:20260101T090000Z/20260101T100000Z",
			"EXDATE: unsupported VALUE=PERIOD"},
		{"DTSTART;;X=1:20260101T090000Z\nRRULE:FREQ=DAILY", "DTSTART: DTSTART unsupported parameter: "},
		{"DTSTART:2026:0101T090000Z\nRRULE:FREQ=DAILY", "DTSTART: DTSTART unsupported parameter: 2026"},
		{"DTSTART:2026:01:01T090000Z\nRRULE:FREQ=DAILY", "DTSTART: DTSTART bad format"},
	}
	for _, c := range exact {
		for _, m := range contentLineModes {
			_, err := m.p.RRuleSet(c.in)
			if err == nil || err.Error() != c.err {
				t.Errorf("%s: RRuleSet(%q) error = %v, want %q", m.name, c.in, err, c.err)
			}
		}
	}
	rejected := []string{
		// A lower-case VALUE that is still unsupported.
		"DTSTART;value=period:20260101T090000Z\nRRULE:FREQ=DAILY",
	}
	// A TZID value keeps its case and goes to time.LoadLocation as written.
	// Zone names are case-sensitive where the zone database is (Linux,
	// Windows' embedded copy) but not on a case-insensitive file system such
	// as macOS's default, so the parser must fail exactly when Go does.
	if _, err := time.LoadLocation("america/new_YORK"); err != nil {
		rejected = append(rejected, "DTSTART;TZID=america/new_YORK:20260101T090000\nRRULE:FREQ=DAILY")
	}
	for _, in := range rejected {
		for _, m := range contentLineModes {
			if _, err := m.p.RRuleSet(in); err == nil {
				t.Errorf("%s: RRuleSet(%q) parsed; want an error", m.name, in)
			}
		}
	}
	// An unterminated quoted value names its property.
	for _, c := range []struct{ in, err string }{
		{"DTSTART;TZID=\"America/New_York:20260101T090000\nRRULE:FREQ=DAILY", "DTSTART: unterminated quoted parameter value"},
		{"DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY\nRDATE;X-A=\"a:20260101T090000Z", "RDATE: unterminated quoted parameter value"},
		{"DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY\nEXDATE;X-A=\"a:20260101T090000Z", "EXDATE: unterminated quoted parameter value"},
		{"DTSTART:20260101T090000Z\nRRULE;X-A=\"a:FREQ=DAILY", "RRULE: unterminated quoted parameter value"},
		{"DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY\nEXRULE;X-A=\"a:FREQ=DAILY", "EXRULE: unterminated quoted parameter value"},
	} {
		for _, m := range contentLineModes {
			if _, err := m.p.RRuleSet(c.in); errText(err) != c.err {
				t.Errorf("%s: RRuleSet(%q) error = %v, want %q", m.name, c.in, err, c.err)
			}
		}
	}
	for _, m := range contentLineModes {
		if _, err := m.p.RRule("DTSTART=20260101T090000Z;FREQ=DAILY\nRRULE;X=\"a:FREQ=DAILY"); err == nil {
			t.Errorf("%s: RRule with unterminated quote parsed", m.name)
		}
		if _, err := m.p.ROption("RRULE;X-A=\"a:FREQ=DAILY", time.UTC); errText(err) != "RRULE: unterminated quoted parameter value" {
			t.Errorf("%s: ROption unterminated quote: %v", m.name, err)
		}
	}
	for _, in := range []string{"VALUE=PERIOD:20260101T090000Z/20260101T100000Z", "TZID=\"UTC:20260101T090000Z"} {
		if _, err := StrToDates(in); err == nil {
			t.Errorf("StrToDates(%q) parsed; want an error", in)
		}
	}
}

// TestContentLineIndentedAfterIgnoredLine: an indented line that
// follows a line rrule-go ignores is a fold, so it joins the ignored line.
func TestContentLineIndentedAfterIgnoredLine(t *testing.T) {
	for _, m := range contentLineModes {
		// After an unknown property, the indented RRULE becomes part of it:
		// the set has no RRULE.
		set, err := m.p.RRuleSet("DTSTART:20260101T090000Z\nX-UNKNOWN:a\n RRULE:FREQ=DAILY;COUNT=2\nRDATE:20260105T090000Z")
		if err != nil {
			t.Fatalf("%s: %v", m.name, err)
		}
		if set.GetRRule() != nil {
			t.Errorf("%s: the indented RRULE after an ignored line must join that line", m.name)
		}
		if got := set.All(); len(got) != 1 {
			t.Errorf("%s: occurrences = %v, want only the RDATE", m.name, got)
		}
		// After an EXRULE, the joined text is still an EXRULE (ignored).
		if _, err := m.p.RRuleSet("DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=2\nEXRULE:FREQ=WEEKLY\n ;INTERVAL=2"); err != nil {
			t.Errorf("%s: EXRULE continuation: %v", m.name, err)
		}
	}
}

// TestContentLineNonASCIIName: v1.11.1 sliced a line by the byte length of
// its upper-cased name, so a name whose upper case is longer (U+0250 is two
// bytes, its upper case U+2C6F three) panicked with "slice bounds out of
// range". It must return an error or parse, never panic.
func TestContentLineNonASCIIName(t *testing.T) {
	inputs := []string{
		"\u0250:",
		"\u0250\u0250\u0250:x",
		"DTSTART:20260101T090000Z\n\u0250:",
		"DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=1\n\u0250;X=1:y",
		"\u0250:20260101T090000Z\nRRULE:FREQ=DAILY",
	}
	for _, in := range inputs {
		for _, m := range contentLineModes {
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Errorf("%s: %q panicked: %v", m.name, in, r)
					}
				}()
				_, _ = m.p.RRuleSet(in)
				_, _ = m.p.RRuleSetFromLines(strings.Split(in, "\n"), time.UTC)
				_, _ = m.p.ROption(in, time.UTC)
			}()
		}
	}
}

// TestContentLineFromLinesBlankLine checks that RRuleSetFromLines drops only
// one final line ending from each element, so a blank line inside an element
// is still an empty content line and still an error, as in v1.11.1.
func TestContentLineFromLinesBlankLine(t *testing.T) {
	for _, m := range contentLineModes {
		for _, lines := range [][]string{
			{"RRULE:FREQ=DAILY;COUNT=1\n\n", "RDATE:20260105T090000Z"},
			{"RRULE:FREQ=DAILY;COUNT=1\r\n\r\n", "RDATE:20260105T090000Z"},
			{"RRULE:FREQ=DAILY;COUNT=1\n\nRDATE:20260105T090000Z"},
		} {
			if _, err := m.p.RRuleSetFromLines(lines, time.UTC); errText(err) != "bad format " {
				t.Errorf("%s: RRuleSetFromLines(%q) = %v, want bad format", m.name, lines, err)
			}
		}
		for _, lines := range [][]string{
			{"DTSTART:20260101T090000Z\r\n", "RRULE:FREQ=DAILY;COUNT=1\n"},
			{"DTSTART:20260101T090000Z\r", "RRULE:FREQ=DAILY;COUNT=1"},
		} {
			if _, err := m.p.RRuleSetFromLines(lines, time.UTC); err != nil {
				t.Errorf("%s: RRuleSetFromLines(%q): %v", m.name, lines, err)
			}
		}
	}
}

// TestContentLineExruleKeysKeepCase pins that the ignored EXRULE's legacy
// consistency check still matches its keys case-sensitively: v1.11.1 accepts
// a lower-case EXRULE DTSTART that conflicts with the set's, and so does this
// release.
func TestContentLineExruleKeysKeepCase(t *testing.T) {
	text := "DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=2\nEXRULE:dtstart=20260102T090000Z"
	for _, m := range contentLineModes {
		s, err := m.p.RRuleSet(text)
		if err != nil {
			t.Errorf("%s: RRuleSet: %v", m.name, err)
			continue
		}
		if got := len(s.All()); got != 2 {
			t.Errorf("%s: %d occurrences, want 2", m.name, got)
		}
		if _, err := m.p.RRuleSetFromLines(strings.Split(text, "\n"), time.UTC); err != nil {
			t.Errorf("%s: RRuleSetFromLines: %v", m.name, err)
		}
	}
	// Upper case is checked, as before.
	if _, err := StrToRRuleSet("DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=2\nEXRULE:DTSTART=20260102T090000Z"); err == nil {
		t.Error("conflicting upper-case EXRULE DTSTART accepted")
	}
}

func TestElementLinesPlainInputNotCopied(t *testing.T) {
	in := []string{"DTSTART:20260101T090000Z", "RRULE:FREQ=DAILY;COUNT=2", ""}
	if out := elementLines(in); &out[0] != &in[0] || len(out) != len(in) {
		t.Error("plain input was copied")
	}
	if n := testing.AllocsPerRun(100, func() { elementLines(in) }); n != 0 {
		t.Errorf("elementLines allocates %v times on plain input", n)
	}
}

// TestLogicalLinesRejoinsUTF8 checks the bytes directly: a fold that splits a
// multi-octet UTF-8 sequence gives back the original sequence.
func TestLogicalLinesRejoinsUTF8(t *testing.T) {
	for _, brk := range []string{"\r\n ", "\n ", "\r ", "\n\t"} {
		in := "X-NAME:caf\xc3" + brk + "\xa9 \xe2\x82" + brk + "\xac\nRRULE:FREQ=DAILY"
		got := logicalLines(in)
		if len(got) != 2 || got[0] != "X-NAME:café €" || got[1] != "RRULE:FREQ=DAILY" {
			t.Errorf("logicalLines(%q) = %q", in, got)
		}
	}
}

// TestContentLineRepeatedValue checks that every VALUE parameter is checked,
// as in v1.11.1, through the helpers and both set entry points (review 3).
func TestContentLineRepeatedValue(t *testing.T) {
	accepted := []string{
		"DTSTART;VALUE=DATE-TIME;value=date-time:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=1\nRDATE;VALUE=DATE-TIME;VALUE=DATE-TIME:20260105T090000Z",
		"DTSTART;VALUE=DATE;VALUE=DATE:20260101\nRRULE:FREQ=DAILY;COUNT=1\nEXDATE;VALUE=DATE;value=DATE:20260102",
	}
	rejected := []struct{ in, err string }{
		{"DTSTART;VALUE=PERIOD;VALUE=DATE-TIME:20260101T090000Z\nRRULE:FREQ=DAILY", "DTSTART: unsupported VALUE=PERIOD"},
		{"DTSTART;VALUE=DATE-TIME;VALUE=PERIOD:20260101T090000Z\nRRULE:FREQ=DAILY", "DTSTART: unsupported VALUE=PERIOD"},
		// An RDATE with VALUE=PERIOD takes exactly one VALUE parameter (#56).
		{"DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY\nRDATE;VALUE=PERIOD;VALUE=DATE-TIME:20260105T090000Z", "RDATE: VALUE=PERIOD must be the only VALUE parameter"},
		{"DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY\nEXDATE;VALUE=DATE;VALUE=PERIOD:20260105", "EXDATE: unsupported VALUE=PERIOD"},
	}
	for _, m := range contentLineModes {
		for _, in := range accepted {
			if _, err := m.p.RRuleSet(in); err != nil {
				t.Errorf("%s: RRuleSet(%q): %v", m.name, in, err)
			}
			if _, err := m.p.RRuleSetFromLines(strings.Split(in, "\n"), time.UTC); err != nil {
				t.Errorf("%s: RRuleSetFromLines(%q): %v", m.name, in, err)
			}
		}
		for _, c := range rejected {
			if _, err := m.p.RRuleSet(c.in); errText(err) != c.err {
				t.Errorf("%s: RRuleSet(%q) = %v, want %q", m.name, c.in, err, c.err)
			}
			if _, err := m.p.RRuleSetFromLines(strings.Split(c.in, "\n"), time.UTC); errText(err) != c.err {
				t.Errorf("%s: RRuleSetFromLines(%q) = %v, want %q", m.name, c.in, err, c.err)
			}
		}
	}
	if _, err := StrToDtStart("VALUE=DATE-TIME;VALUE=PERIOD:20260101T090000Z", time.UTC); errText(err) != "unsupported VALUE=PERIOD" {
		t.Errorf("StrToDtStart repeated VALUE: %v", err)
	}
	if _, err := StrToDtStart("VALUE=DATE;value=date:20260101", time.UTC); err != nil {
		t.Errorf("StrToDtStart repeated DATE: %v", err)
	}
	if _, err := StrToDates("VALUE=DATE-TIME;VALUE=PERIOD:20260101T090000Z"); errText(err) != "unsupported VALUE=PERIOD" {
		t.Errorf("StrToDates repeated VALUE: %v", err)
	}
	if _, err := StrToDates("VALUE=DATE;VALUE=DATE:20260101"); err != nil {
		t.Errorf("StrToDates repeated DATE: %v", err)
	}
}

// TestContentLineUnsupportedValue pins the unsupported-VALUE error through
// every entry point: the property is named once and the value is given as
// written.
func TestContentLineUnsupportedValue(t *testing.T) {
	for _, m := range contentLineModes {
		for _, c := range []struct{ in, err string }{
			{"DTSTART;VALUE=period:20260101T090000Z\nRRULE:FREQ=DAILY", "DTSTART: unsupported VALUE=period"},
			{"DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY\nEXDATE;VALUE=\"PERIOD\":20260105T090000Z", "EXDATE: unsupported VALUE=PERIOD"},
			{"DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY\nRDATE;VALUE=TEXT:x", "RDATE: unsupported VALUE=TEXT"},
		} {
			if _, err := m.p.RRuleSet(c.in); errText(err) != c.err {
				t.Errorf("%s: RRuleSet(%q) = %v, want %q", m.name, c.in, err, c.err)
			}
		}
		if _, err := m.p.ROption("DTSTART;VALUE=PERIOD:20260101T090000Z\nRRULE:FREQ=DAILY", time.UTC); errText(err) != "DTSTART: unsupported VALUE=PERIOD" {
			t.Errorf("%s: ROption: %v", m.name, err)
		}
	}
	if _, err := StrToDatesInLoc("VALUE=PERIOD:20260101T090000Z/20260101T100000Z", time.UTC); errText(err) != "unsupported VALUE=PERIOD" {
		t.Errorf("StrToDatesInLoc: %v", err)
	}
}

// TestContentLineUnfoldsOnce checks that folds are removed exactly once
// (RFC 5545 section 3.1): a blank line followed by a line that starts with two
// spaces is a blank line plus a line that starts with one space, not a fold
// of the line before the blank line. Every entry point agrees, in every
// line-ending style.
func TestContentLineUnfoldsOnce(t *testing.T) {
	for _, nl := range []string{"\n", "\r\n", "\r"} {
		set := "DTSTART:20260101T090000Z" + nl + "RRULE:FREQ=DAILY;" + nl + nl + "  COUNT=2"
		rule := "DTSTART:20260101T090000Z" + nl + "RRULE:FREQ=DAILY;" + nl + nl + "  COUNT=2"
		for _, m := range contentLineModes {
			if s, err := m.p.RRuleSet(set); err == nil {
				t.Errorf("%s %q: RRuleSet accepted %q", m.name, nl, s.String())
			}
			if nl == "\n" {
				if s, err := m.p.RRuleSetFromLines(strings.Split(set, "\n"), time.UTC); err == nil {
					t.Errorf("%s: RRuleSetFromLines accepted %q", m.name, s.String())
				}
			}
			if o, err := m.p.ROption(rule, time.UTC); err == nil {
				t.Errorf("%s %q: ROption accepted %q", m.name, nl, o.String())
			}
		}
		// One fold, then the same text trimmed at both ends, still parses.
		ok := "  " + nl + " " + "DTSTART:20260101T090000Z" + nl + "RRULE:FREQ=DAILY;" + nl + " COUNT=2" + nl + "  "
		for _, m := range contentLineModes {
			s, err := m.p.RRuleSet(ok)
			if err != nil || s.String() != "DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=2" {
				t.Errorf("%s %q: RRuleSet(%q) = %v, %v", m.name, nl, ok, s, err)
			}
		}
	}
}

// Continuation elements are joined once per logical line, so the work grows
// linearly with the input.
func TestElementLinesContinuationsLinear(t *testing.T) {
	ss := []string{"X-IGNORED:"}
	for i := 0; i < 2000; i++ {
		ss = append(ss, " "+strings.Repeat("a", 74))
	}
	ss = append(ss, "RDATE:20260101T000000Z", " ", "\tb\r\nX-Y:1\r\n z")
	lines := elementLines(ss)
	if len(lines) != 3 || len(lines[0]) != len("X-IGNORED:")+2000*74 ||
		lines[1] != "RDATE:20260101T000000Zb" || lines[2] != "X-Y:1z" {
		t.Fatalf("lines %d %q %q", len(lines), lines[len(lines)-2], lines[len(lines)-1])
	}
	if allocs := testing.AllocsPerRun(5, func() { elementLines(ss) }); allocs > 50 {
		t.Errorf("%v allocations for 2000 continuations", allocs)
	}
}
