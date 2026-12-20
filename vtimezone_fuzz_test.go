//go:build go1.18
// +build go1.18

package rrule

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// vtzFuzzBound is the per-input bound on compiling one fuzzed VTIMEZONE. It is
// generous: the limits bound the worst accepted VTIMEZONE at 250 ms on a
// development machine without fuzzing instrumentation, and fuzz inputs are
// far smaller.
const vtzFuzzBound = 2 * time.Second

// vtzFuzzEnd is where a compiled zone's supported instants end.
var vtzFuzzEnd = time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC).Unix()

// FuzzVTimezone checks ParseVTimezone on mutated VTIMEZONE text, and on a
// VTIMEZONE built from fuzzed bytes (which usually compiles, where mutated
// text usually does not):
//   - no input panics;
//   - compiling takes less than vtzFuzzBound;
//   - a compiled location agrees with the reference evaluator (newRefZone)
//     on offset, name and DST flag at every onset, a second either side of
//     it, between onsets and at the ends of the supported range.
//
// Run with
//
//	go test -run=^$ -fuzz=FuzzVTimezone -fuzztime=60s
func FuzzVTimezone(f *testing.F) {
	for _, s := range []string{
		vtzText("America/New_York", usStandard, usDaylight),
		outlookEastern,
		setposPair,
		"BEGIN:VCALENDAR\r\nVERSION:2.0\r\n" + strings.Replace(outlookEastern, "\n", "\r\n", -1) + "\r\nEND:VCALENDAR",
		vtzText("Fixed", obsText("STANDARD", "19700101T000000", "+0530", "+0530", "TZNAME:IST")),
		vtzText("Counted", obsText("DAYLIGHT", "20000326T020000", "+0100", "+0200",
			"RRULE:FREQ=YEARLY;BYMONTH=3;BYDAY=-1SU;COUNT=5", "TZNAME:CEST"),
			obsText("STANDARD", "20001029T030000", "+0200", "+0100",
				"RRULE:FREQ=YEARLY;BYMONTH=10;BYDAY=-1SU;UNTIL=20051030T010000Z", "TZNAME:CET")),
		vtzText("Rdates", obsText("STANDARD", "19800101T000000", "+0200", "+0100",
			"RDATE:19850101T000000,19900101T000000", "TZNAME:A\\,B"),
			obsText("DAYLIGHT", "19820101T000000", "+0100", "+0200", "RDATE:19870101T000000", "TZNAME:C")),
		vtzText("Apia", obsText("STANDARD", "20111230T000000", "-1000", "+1400", "TZNAME:+14"),
			obsText("STANDARD", "20000101T000000", "-1100", "-1000")),
		vtzText("Seconds", obsText("STANDARD", "19700101T000000", "+053328", "+0530", "TZNAME:IST"),
			obsText("STANDARD", "19600101T000000", "+0500", "+053328")),
		vtzText("Zero", obsText("STANDARD", "00010101T000000", "+0000", "+0100",
			"RRULE:FREQ=YEARLY;BYMONTH=1;BYMONTHDAY=1;COUNT=3")),
		vtzText("Late", obsText("STANDARD", "99991231T120000", "+0100", "+0200")),
		vtzText("\"Quoted;Name\"", usStandard),
	} {
		f.Add(s, []byte(nil))
	}
	for i, d := range [][]byte{
		{1, 0x00, 4, 8, 0x13, 0x22, 1, 0x80, 9, 7, 0x21, 0x31, 2},
		{3, 0x41, 2, 3, 0x05, 0x10, 0, 0x02, 5, 6, 0x33, 0x40, 0, 0x81, 7, 1, 0x17, 0x01, 3},
		{0, 0x03, 0, 12, 0x00, 0x00, 4},
		{2, 0x24, 14, 15, 0xff, 0xfe, 3, 0x25, 15, 14, 0x7f, 0x01, 1, 0x26, 1, 2, 0x40, 0x99, 2},
	} {
		f.Add(fmt.Sprintf("seed %d", i), d)
	}
	f.Fuzz(func(t *testing.T, text string, data []byte) {
		if len(text) > 4096 || len(data) > 256 {
			return
		}
		fuzzVTimezoneText(t, text)
		if len(data) > 0 {
			fuzzVTimezoneText(t, fuzzVTimezoneFromBytes(data))
		}
	})
}

// fuzzOffsets are the offsets the structured inputs choose from: whole,
// half and quarter hours, seconds, and both extremes.
var fuzzOffsets = []string{"+0000", "+0100", "+0200", "-0500", "-0400", "+0530", "+0545", "+1030", "+1100",
	"+1400", "-1000", "-1100", "+053328", "-0001", "+2359", "-235959"}

// fuzzVTimezoneFromBytes builds a VTIMEZONE from data, so that the agreement
// with the reference evaluator is exercised on inputs that usually compile:
// up to four observances, each with an offset pair, a DTSTART, an optional
// yearly rule (BYDAY ordinal, BYMONTHDAY, or last Sunday by BYSETPOS, with
// COUNT or UNTIL), up to three RDATEs, and an optional TZNAME.
func fuzzVTimezoneFromBytes(data []byte) string {
	at := 0
	next := func() int {
		if at >= len(data) {
			return 0
		}
		at++
		return int(data[at-1])
	}
	n := 1 + next()%4
	var parts []string
	for i := 0; i < n; i++ {
		flags := next()
		kind := "STANDARD"
		if flags&1 != 0 {
			kind = "DAYLIGHT"
		}
		from, to := fuzzOffsets[next()%len(fuzzOffsets)], fuzzOffsets[next()%len(fuzzOffsets)]
		ym := next()<<8 | next()
		year := []int{1601, 1970, 2000, 1}[flags>>1&3] + ym%400
		if flags&0x80 != 0 {
			year = 9999 - ym%3
		}
		month := (i*3+next())%12 + 1
		start := fmt.Sprintf("%04d%02d%02dT%02d%02d00", year, month, 1+ym%28, ym%24, ym%4*15)
		var extra []string
		switch flags >> 3 & 7 {
		case 1:
			extra = append(extra, fmt.Sprintf("RRULE:FREQ=YEARLY;BYMONTH=%d;BYDAY=%dSU", month, 1+ym%4))
		case 2:
			extra = append(extra, fmt.Sprintf("RRULE:FREQ=YEARLY;BYMONTH=%d;BYMONTHDAY=%d;COUNT=%d", month, 1+ym%31, 1+ym%7))
		case 3:
			extra = append(extra, fmt.Sprintf("RRULE:FREQ=YEARLY;BYMONTH=%d;BYDAY=SU;BYSETPOS=-1;UNTIL=%04d0101T000000Z", month, year+ym%60))
		case 4:
			extra = append(extra, fmt.Sprintf("RRULE:FREQ=YEARLY;BYMONTH=%d;BYDAY=-1SU", month))
		}
		for r := 0; r < flags>>6&3; r++ {
			v := next()
			ry := year - 50 + v%120
			if ry > 9999 {
				ry = 9999
			} else if ry < 0 {
				ry = 0
			}
			extra = append(extra, fmt.Sprintf("RDATE:%04d%02d%02dT%02d0000", ry, 1+v%12, 1+v%28, v%24))
		}
		if flags&4 != 0 {
			extra = append(extra, fmt.Sprintf("TZNAME:Z%d", i))
		}
		parts = append(parts, obsText(kind, start, from, to, extra...))
	}
	return vtzText("Fuzz/Zone", parts...)
}

// fuzzVTimezoneText compiles text and checks it against the bound and the
// reference evaluator.
func fuzzVTimezoneText(t *testing.T, text string) {
	start := time.Now()
	loc, err := ParseVTimezone(text)
	if d := time.Since(start); d > vtzFuzzBound {
		t.Fatalf("compiling took %v (err %v)\n text %q", d, err, text)
	}
	if err != nil {
		return
	}
	ref := fuzzRefZone(text)
	if ref == nil || ref.unsupported != "" {
		return
	}
	// The location's DST flags, independently of its offsets and names.
	zones, err := compileZonesText(text)
	if err != nil {
		t.Fatalf("ParseVTimezone accepted the text, the compiler did not: %v\n text %q", err, text)
	}
	d := decodeTZif(t, zones)
	for _, at := range ref.samples() {
		if at >= vtzFuzzEnd {
			continue
		}
		want := ref.lookup(at)
		name, off := time.Unix(at, 0).In(loc).Zone()
		got := d.lookup(at)
		if name != want.name || off != want.offset || got.isDST != want.isDST {
			t.Fatalf("at %s: %s %+d dst=%v, reference %s %+d dst=%v\n text %q", time.Unix(at, 0).UTC().Format(time.RFC3339),
				name, off, got.isDST, want.name, want.offset, want.isDST, text)
		}
	}
}

// refTB turns the reference evaluator's fatal errors into panics, so that
// fuzzRefZone can recover from them.
type refTB struct{ testing.TB }

type refFailure struct{}

func (refTB) Helper()                                   {}
func (refTB) Fatal(args ...interface{})                 { panic(refFailure{}) }
func (refTB) Fatalf(format string, args ...interface{}) { panic(refFailure{}) }

// fuzzRefZone reads text with the reference evaluator, or returns nil when
// the evaluator cannot read it: it reads the plain line forms the tests write
// (one property per line, no blank lines inside an observance, no ':' inside
// parameters), and the compiler accepts more forms than that. Only the
// evaluator's own failures are recovered; the compiler under test runs
// outside this function.
func fuzzRefZone(text string) (ref *refZone) {
	defer func() {
		if recover() != nil {
			ref = nil
		}
	}()
	return newRefZone(refTB{}, text)
}

// compileZonesText compiles the single VTIMEZONE in text, as ParseVTimezone
// reads it, and returns its TZif data.
func compileZonesText(text string) ([]byte, error) {
	_, zones, _, err := splitComponents(logicalLines(text))
	if err != nil {
		return nil, err
	}
	if len(zones) != 1 {
		return nil, fmt.Errorf("%d VTIMEZONE components, want 1", len(zones))
	}
	_, data, err := compileTZif(zones[0], newParseBudget())
	return data, err
}

// Lines of the fixed set FuzzComponents wraps.
var (
	fcRuleLines = []string{
		"DTSTART;TZID=America/New_York:20250308T090000",
		"RRULE:FREQ=DAILY;COUNT=3",
	}
	fcSetLines = []string{
		"RDATE:20250320T120000Z",
		"EXDATE;TZID=America/New_York:20250309T090000",
	}
	// Components that are never candidates where FuzzComponents puts them.
	fcNested = []string{"VALARM", "X-FOO", "valarm", "X-Comp", "VEVENT", "VTODO", "VCALENDAR"}
	// Names the arbitrary structure uses.
	fcAny = []string{"VCALENDAR", "VEVENT", "VTODO", "VJOURNAL", "VALARM", "VTIMEZONE", "STANDARD",
		"DAYLIGHT", "X-FOO", "vevent", "Vcalendar"}
)

// fcJunk returns the lines of junk that cannot change the text's structure:
// no delimiter, no line break or fold, so each stays one line where it is put.
func fcJunk(junk string) []string {
	var out []string
	for _, l := range strings.Split(junk, "\n") {
		if l == "" || strings.ContainsAny(l, "\r") || l[0] == ' ' || l[0] == '\t' || isDelimiter(l) {
			continue
		}
		out = append(out, l)
	}
	return out
}

// FuzzComponents checks the component pass on BEGIN and END lines generated
// around a fixed set, in both modes and through every entry point:
//   - no input panics;
//   - well-formed text, with the set's lines in its candidate component
//     (bare, VEVENT, VCALENDAR with a VEVENT, or VCALENDAR) and arbitrary
//     lines inside nested non-candidate components, parses exactly as the
//     set's lines alone;
//   - with arbitrary BEGIN and END lines, unbalanced text is an error in both
//     modes, and text with no delimiter is passed through unchanged.
//
// Run with
//
//	go test -run=^$ -fuzz=FuzzComponents -fuzztime=60s
func FuzzComponents(f *testing.F) {
	f.Add([]byte{0, 1, 0, 1, 3, 2, 0}, "DTSTART:19990101T000000Z\nRRULE:FREQ=YEARLY")
	f.Add([]byte{2, 2, 0, 5, 7, 3, 2, 0, 0}, "RDATE:20250101T000000Z\nEXDATE:20250309T140000Z\nSUMMARY:x")
	f.Add([]byte{4, 3, 1, 3, 2, 0}, "TRIGGER:-PT15M\nACTION:DISPLAY")
	f.Add([]byte{6, 1, 9, 13, 3, 2, 3, 2}, "DTSTART;TZID=Europe/Berlin:20250101T000000\nmalformed line")
	f.Add([]byte{1, 1, 6, 0, 3, 2}, "TZID:X\nDTSTART:20250101T000000")
	f.Add([]byte{3, 5, 9, 0, 6, 0}, "END")
	f.Add([]byte{5, 0, 0}, "")
	// Arbitrary text whose RRULE replaces the fixture's with one that has
	// no end.
	f.Add([]byte{1, 0, 0, 3}, "RRULE:FREQ=SECONDLY")
	f.Fuzz(func(t *testing.T, ops []byte, junk string) {
		if len(ops) > 64 || len(junk) > 512 {
			return
		}
		var head byte
		if len(ops) > 0 {
			head, ops = ops[0], ops[1:]
		}
		set := append([]string(nil), fcRuleLines...)
		ruleOnly := head&2 == 0
		if !ruleOnly {
			set = append(set, fcSetLines...)
		}
		junkLines := fcJunk(junk)
		if head&1 == 0 {
			fcWellFormed(t, head, ops, set, junkLines, ruleOnly)
		} else {
			fcArbitrary(t, ops, set, junkLines)
		}
	})
}

func fcWellFormed(t *testing.T, head byte, ops []byte, set, junk []string, ruleOnly bool) {
	var lines []string
	wrapper := head >> 2 % 4
	switch wrapper {
	case 1:
		lines = append(lines, "BEGIN:VEVENT")
	case 2:
		lines = append(lines, "BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//fuzz//EN", "BEGIN:VEVENT")
	case 3:
		lines = append(lines, "BEGIN:VCALENDAR")
	}
	var stack []string
	nextSet, nextJunk := 0, 0
	for _, b := range ops {
		switch b % 4 {
		case 0:
			if nextSet < len(set) && len(stack) == 0 {
				lines = append(lines, set[nextSet])
				nextSet++
			}
		case 1:
			name := fcNested[int(b>>2)%len(fcNested)]
			if len(stack) == 0 && (isEventComponent(asciiUpper(name)) || asciiUpper(name) == "VCALENDAR") {
				// A candidate at this level: nest it inside one that is not.
				lines = append(lines, "BEGIN:X-OUTER")
				stack = append(stack, "X-OUTER")
			}
			if b&0x40 != 0 {
				lines = append(lines, "BEGIN;X-P=1:"+name)
			} else {
				lines = append(lines, "BEGIN:"+name)
			}
			stack = append(stack, name)
		case 2:
			if len(stack) > 0 {
				lines = append(lines, "END:"+stack[len(stack)-1])
				stack = stack[:len(stack)-1]
			}
		case 3:
			if len(stack) > 0 && len(junk) > 0 {
				lines = append(lines, junk[nextJunk%len(junk)])
				nextJunk++
			}
		}
	}
	for len(stack) > 0 {
		lines = append(lines, "END:"+stack[len(stack)-1])
		stack = stack[:len(stack)-1]
	}
	lines = append(lines, set[nextSet:]...)
	switch wrapper {
	case 1:
		lines = append(lines, "END:VEVENT")
	case 2:
		lines = append(lines, "END:VEVENT", "END:VCALENDAR")
	case 3:
		lines = append(lines, "END:VCALENDAR")
	}
	text := strings.Join(lines, "\n")
	alone := strings.Join(set, "\n")
	for _, p := range vpModes {
		for _, e := range vpEntryPoints(p) {
			if e.rule && !ruleOnly {
				continue
			}
			want, wantErr := e.parse(alone)
			got, gotErr := e.parse(text)
			if (wantErr == nil) != (gotErr == nil) || gotErr != nil && gotErr.Error() != wantErr.Error() {
				t.Fatalf("%s %s: error %v, the set alone %v\n text %q", vpMode(p), e.name, gotErr, wantErr, text)
			}
			if gotErr != nil {
				continue
			}
			if got.str != want.str || !vpTimesEqual(got.all, want.all) {
				t.Fatalf("%s %s: %q %v, the set alone %q %v\n text %q", vpMode(p), e.name, got.str, got.all, want.str, want.all, text)
			}
		}
	}
}

func fcArbitrary(t *testing.T, ops []byte, set, junk []string) {
	var lines, stack []string
	balanced := true
	nextSet, nextJunk := 0, 0
	for _, b := range ops {
		switch b % 4 {
		case 0:
			if nextSet < len(set) {
				lines = append(lines, set[nextSet])
				nextSet++
			}
		case 1:
			name := fcAny[int(b>>2)%len(fcAny)]
			lines = append(lines, "BEGIN:"+name)
			stack = append(stack, asciiUpper(name))
		case 2:
			name := fcAny[int(b>>2)%len(fcAny)]
			if b&0x80 != 0 && len(stack) > 0 {
				name = stack[len(stack)-1]
			}
			lines = append(lines, "END:"+name)
			if len(stack) == 0 || stack[len(stack)-1] != asciiUpper(name) {
				balanced = false
			} else {
				stack = stack[:len(stack)-1]
			}
		case 3:
			if len(junk) > 0 {
				lines = append(lines, junk[nextJunk%len(junk)])
				nextJunk++
			}
		}
	}
	lines = append(lines, set[nextSet:]...)
	if len(stack) > 0 {
		balanced = false
	}
	text := strings.Join(lines, "\n")

	logical := logicalLines(text)
	hasDelimiter := false
	for _, l := range logical {
		if isDelimiter(l) {
			hasDelimiter = true
		}
	}
	if !hasDelimiter {
		props, zones, candidate, err := splitComponents(logical)
		if err != nil || zones != nil || candidate != "" || len(props) != len(logical) ||
			len(props) > 0 && &props[0] != &logical[0] {
			t.Fatalf("text with no delimiter was not passed through unchanged\n text %q", text)
		}
	}
	for _, p := range vpModes {
		for _, e := range vpEntryPoints(p) {
			r, err := e.parse(text)
			if hasDelimiter && !balanced && err == nil {
				t.Fatalf("%s %s: unbalanced text accepted\n text %q", vpMode(p), e.name, text)
			}
			if err == nil && r.set != nil {
				_ = r.set.String()
			}
		}
	}
}
