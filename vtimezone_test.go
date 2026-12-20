package rrule

import (
	"fmt"
	"math/rand"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// ---------------------------------------------------------------------------
// Builders.

// obsText builds one observance: kind is STANDARD or DAYLIGHT.
func obsText(kind, dtstart, from, to string, extra ...string) string {
	lines := []string{"BEGIN:" + kind, "DTSTART:" + dtstart, "TZOFFSETFROM:" + from, "TZOFFSETTO:" + to}
	lines = append(lines, extra...)
	lines = append(lines, "END:"+kind)
	return strings.Join(lines, "\n")
}

// vtzText builds a VTIMEZONE from a TZID and observance (or property) texts.
func vtzText(tzid string, parts ...string) string {
	return "BEGIN:VTIMEZONE\nTZID:" + tzid + "\n" + strings.Join(parts, "\n") + "\nEND:VTIMEZONE"
}

var (
	usStandard = obsText("STANDARD", "19701101T020000", "-0400", "-0500",
		"RRULE:FREQ=YEARLY;BYMONTH=11;BYDAY=1SU", "TZNAME:EST")
	usDaylight = obsText("DAYLIGHT", "19700308T020000", "-0500", "-0400",
		"RRULE:FREQ=YEARLY;BYMONTH=3;BYDAY=2SU", "TZNAME:EDT")
	// The Outlook and Exchange shape: every DTSTART is 1601-01-01 02:00, off
	// the rule's dates.
	outlookStandard = obsText("STANDARD", "16010101T020000", "-0400", "-0500",
		"RRULE:FREQ=YEARLY;BYDAY=1SU;BYMONTH=11")
	outlookDaylight = obsText("DAYLIGHT", "16010101T020000", "-0500", "-0400",
		"RRULE:FREQ=YEARLY;BYDAY=2SU;BYMONTH=3")
	outlookEastern = vtzText("Eastern Standard Time", outlookStandard, outlookDaylight)
	// The realistic BYSETPOS pair: the last Sunday of March and October.
	setposDaylight = obsText("DAYLIGHT", "16010101T020000", "+0100", "+0200",
		"RRULE:FREQ=YEARLY;BYMONTH=3;BYDAY=SU;BYSETPOS=-1", "TZNAME:CEST")
	setposStandard = obsText("STANDARD", "16010101T030000", "+0200", "+0100",
		"RRULE:FREQ=YEARLY;BYMONTH=10;BYDAY=SU;BYSETPOS=-1", "TZNAME:CET")
	setposPair = vtzText("Central Europe", setposDaylight, setposStandard)
)

// zoneSource splits text into its single VTIMEZONE block.
func zoneSource(t testing.TB, text string) vtzSource {
	t.Helper()
	_, zones, _, err := splitComponents(logicalLines(text))
	if err != nil {
		t.Fatal(err)
	}
	if len(zones) != 1 {
		t.Fatalf("%d VTIMEZONE blocks, want 1", len(zones))
	}
	return zones[0]
}

// zoneTZif compiles text's single VTIMEZONE to TZif data under a fresh parse
// budget.
func zoneTZif(t testing.TB, text string) (string, []byte, error) {
	t.Helper()
	return compileTZif(zoneSource(t, text), newParseBudget())
}

func mustZone(t testing.TB, text string) *time.Location {
	t.Helper()
	loc, err := ParseVTimezone(text)
	if err != nil {
		t.Fatalf("ParseVTimezone: %v", err)
	}
	return loc
}

func mustTZif(t testing.TB, text string) decodedTZif {
	t.Helper()
	_, data, err := zoneTZif(t, text)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	return decodeTZif(t, data)
}

// zoneAt returns the name and offset of loc at a UTC time.
func zoneAt(loc *time.Location, y int, m time.Month, d, h, mi, s int) (string, int) {
	return time.Date(y, m, d, h, mi, s, 0, time.UTC).In(loc).Zone()
}

func wantZoneAt(t *testing.T, loc *time.Location, at time.Time, name string, offset int) {
	t.Helper()
	n, off := at.In(loc).Zone()
	if n != name || off != offset {
		t.Fatalf("at %s: %s %+d, want %s %+d", at.UTC().Format(time.RFC3339), n, off, name, offset)
	}
}

// wantErr checks that err names every one of parts.
func wantErr(t *testing.T, err error, parts ...string) {
	t.Helper()
	if err == nil {
		t.Fatalf("no error, want one naming %q", parts)
	}
	for _, p := range parts {
		if !strings.Contains(err.Error(), p) {
			t.Fatalf("error %q does not name %q", err, p)
		}
	}
}

// rawOnsets expands text's single VTIMEZONE and returns its raw onsets as
// UTC times, sorted.
func rawOnsets(t testing.TB, text string) []time.Time {
	t.Helper()
	def, err := readVTimezone(zoneSource(t, text))
	if err != nil {
		t.Fatal(err)
	}
	b := newParseBudget()
	raw, err := def.expand(b, &workCap{limit: zoneWorkLimit, parent: &b.work})
	if err != nil {
		t.Fatal(err)
	}
	out := make([]time.Time, len(raw))
	for i, r := range raw {
		out[i] = time.Unix(r.at, 0).UTC()
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Before(out[j]) })
	return out
}

// ---------------------------------------------------------------------------
// The reference evaluator: a slow, independent reading of a VTIMEZONE. It
// expands each observance with the public rule API in a fixed zone, keeps
// every onset (no pruning, no profile, no type table) and answers a lookup
// from the latest onset at or before the instant. Before the earliest onset it
// applies the type 0 convention. Tests in this package (and the
// VTIMEZONE fuzz target) use it as the oracle for compiled zones.

type refObservance struct {
	daylight bool
	from, to int
	name     string
}

type refOnset struct {
	at  int64
	obs int
}

type refZone struct {
	obs    []refObservance
	onsets []refOnset // sorted by instant
	// unsupported, when not empty, says why the evaluator could not expand
	// the text completely; its lookups are then not an oracle.
	unsupported string
}

// refCycle is 400 Gregorian years in seconds: shifting an instant by it
// shifts its date by exactly 400 years and keeps its weekday.
const refCycle = 146097 * 86400

// refText decodes RFC 5545 TEXT escapes.
var refText = strings.NewReplacer(`\\`, `\`, `\,`, ",", `\;`, ";", `\n`, "\n", `\N`, "\n")

// refOffset parses [+-]HHMM[SS].
func refOffset(t testing.TB, v string) int {
	t.Helper()
	sign := 1
	if v[0] == '-' {
		sign = -1
	}
	n := func(s string) int {
		x, err := strconv.Atoi(s)
		if err != nil {
			t.Fatalf("offset %q: %v", v, err)
		}
		return x
	}
	secs := n(v[1:3])*3600 + n(v[3:5])*60
	if len(v) == 7 {
		secs += n(v[5:7])
	}
	return sign * secs
}

// refNumeric is the numeric name of an offset: +HHMM, or +HHMMSS.
func refNumeric(off int) string {
	sign := "+"
	if off < 0 {
		sign, off = "-", -off
	}
	s := fmt.Sprintf("%s%02d%02d", sign, off/3600, off/60%60)
	if off%60 != 0 {
		s += fmt.Sprintf("%02d", off%60)
	}
	return s
}

func newRefZone(t testing.TB, text string) *refZone {
	t.Helper()
	z := &refZone{}
	var (
		in            bool
		o             refObservance
		dtstart, rule string
		rdates        []string
		haveName      bool
	)
	for _, line := range logicalLines(text) {
		line = strings.TrimSpace(line)
		upper := strings.ToUpper(line)
		switch {
		case upper == "BEGIN:STANDARD" || upper == "BEGIN:DAYLIGHT":
			in, o, dtstart, rule, rdates, haveName = true, refObservance{daylight: upper == "BEGIN:DAYLIGHT"}, "", "", nil, false
			continue
		case upper == "END:STANDARD" || upper == "END:DAYLIGHT":
			in = false
			if o.name == "" {
				o.name = refNumeric(o.to)
			}
			zone := time.FixedZone("", o.from)
			local := func(v string) time.Time {
				tm, err := time.ParseInLocation(LocalDateTimeFormat, v, zone)
				if err != nil {
					t.Fatalf("ref: %q: %v", v, err)
				}
				return tm
			}
			idx := len(z.obs)
			z.obs = append(z.obs, o)
			if rule == "" {
				z.onsets = append(z.onsets, refOnset{local(dtstart).Unix(), idx})
			} else {
				opt, err := StrToROption("RRULE:" + rule)
				if err != nil {
					t.Fatalf("ref: %v", err)
				}
				// Go's zero time is NewRRule's sentinel for "now" (DTSTART)
				// and "none" (UNTIL). When either would be zero, the rule
				// runs 400 years later, which keeps every weekday and leap
				// year, and its occurrences are moved back.
				hasUntil := strings.Contains(strings.ToUpper(rule), "UNTIL=")
				zero := time.Time{}.Unix()
				start, until := local(dtstart).Unix(), opt.Until.Unix()
				shift := int64(0)
				if start == zero || hasUntil && until == zero {
					shift = refCycle
				}
				opt.Dtstart = time.Unix(start+shift, 0).In(zone)
				if hasUntil {
					opt.Until = time.Unix(until+shift, 0).UTC()
				} else {
					opt.Until = time.Date(9999, 12, 31, 23, 59, 59, 0, zone)
				}
				r, err := NewRRule(*opt)
				if err != nil {
					t.Fatalf("ref: %v", err)
				}
				n := 0
				next := r.Iterator()
				for v, ok := next(); ok; v, ok = next() {
					z.onsets = append(z.onsets, refOnset{v.Unix() - shift, idx})
					n++
				}
				// Shifted, the iterator ends at local year 9599 of the
				// rule as written; a rule that might go on is not expanded
				// completely.
				if shift != 0 && !(opt.Count > 0 && n == opt.Count) &&
					!(hasUntil && time.Unix(until, 0).UTC().Year() < 9599) {
					z.unsupported = "a rule with a zero DTSTART or UNTIL runs past local year 9599"
				}
			}
			for _, rd := range rdates {
				for _, v := range strings.Split(rd, ",") {
					z.onsets = append(z.onsets, refOnset{local(v).Unix(), idx})
				}
			}
			continue
		}
		if !in {
			continue
		}
		name := line[:strings.IndexAny(line, ";:")]
		value := line[strings.IndexByte(line, ':')+1:]
		switch strings.ToUpper(name) {
		case "DTSTART":
			dtstart = value
		case "TZOFFSETFROM":
			o.from = refOffset(t, value)
		case "TZOFFSETTO":
			o.to = refOffset(t, value)
		case "RRULE":
			rule = value
		case "RDATE":
			rdates = append(rdates, value)
		case "TZNAME":
			if !haveName {
				o.name, haveName = refText.Replace(value), true
			}
		}
	}
	sort.SliceStable(z.onsets, func(i, j int) bool { return z.onsets[i].at < z.onsets[j].at })
	return z
}

// lookup returns the offset, DST flag and name in force at unix second at.
func (z *refZone) lookup(at int64) zoneType {
	i := sort.Search(len(z.onsets), func(i int) bool { return z.onsets[i].at > at })
	if i == 0 {
		first := z.onsets[0].at
		standard := false
		var from int
		for _, on := range z.onsets {
			if on.at != first {
				break
			}
			from = z.obs[on.obs].from
			if !z.obs[on.obs].daylight {
				standard = true
			}
		}
		return zoneType{offset: from, isDST: standard, name: refNumeric(from)}
	}
	o := z.obs[z.onsets[i-1].obs]
	return zoneType{offset: o.to, isDST: o.daylight, name: o.name}
}

// samples returns every distinct onset, a second either side of it, the
// midpoints between consecutive onsets, and the ends of the range.
func (z *refZone) samples() []int64 {
	out := []int64{
		time.Date(0, 1, 1, 0, 0, 0, 0, time.UTC).Unix(),
		time.Date(1960, 1, 1, 0, 0, 0, 0, time.UTC).Unix(),
		time.Date(9999, 12, 30, 23, 59, 59, 0, time.UTC).Unix(),
	}
	for i, on := range z.onsets {
		if i > 0 && on.at == z.onsets[i-1].at {
			continue
		}
		out = append(out, on.at-1, on.at, on.at+1)
		if i+1 < len(z.onsets) {
			out = append(out, on.at+(z.onsets[i+1].at-on.at)/2)
		}
	}
	return out
}

// checkRef compiles text and compares it with the reference evaluator at
// every sample: offset and name through the loaded location, and the DST flag
// through the decoded TZif.
func checkRef(t *testing.T, text string) *time.Location {
	t.Helper()
	ref := newRefZone(t, text)
	if ref.unsupported != "" {
		t.Fatalf("reference evaluator: %s", ref.unsupported)
	}
	tzid, data, err := zoneTZif(t, text)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	d := decodeTZif(t, data)
	loc, err := time.LoadLocationFromTZData(tzid, data)
	if err != nil {
		t.Fatal(err)
	}
	for _, at := range ref.samples() {
		want := ref.lookup(at)
		name, off := time.Unix(at, 0).In(loc).Zone()
		got := d.lookup(at)
		if name != want.name || off != want.offset || got.isDST != want.isDST {
			t.Fatalf("at %s: %s %+d dst=%v, reference %s %+d dst=%v", time.Unix(at, 0).UTC().Format(time.RFC3339),
				name, off, got.isDST, want.name, want.offset, want.isDST)
		}
	}
	for _, tr := range d.trans {
		if tr.typ == 0 {
			t.Fatalf("a transition at %s refers to type 0", time.Unix(tr.at, 0).UTC())
		}
	}
	return loc
}

// ---------------------------------------------------------------------------
// Validation.

func TestVTimezoneValidation(t *testing.T) {
	std := func(extra ...string) string {
		return vtzText("Test", obsText("STANDARD", "20000101T000000", "+0100", "+0000", extra...))
	}
	withStart := func(line string) string {
		return vtzText("Test", "BEGIN:STANDARD\n"+line+"\nTZOFFSETFROM:+0100\nTZOFFSETTO:+0000\nEND:STANDARD")
	}
	withOffsets := func(from, to string) string {
		return vtzText("Test", obsText("STANDARD", "20000101T000000", from, to))
	}
	cases := []struct {
		name  string
		text  string
		parts []string
	}{
		{"no TZID", "BEGIN:VTIMEZONE\n" + obsText("STANDARD", "20000101T000000", "+0100", "+0000") + "\nEND:VTIMEZONE",
			[]string{"VTIMEZONE (line 1):", "TZID"}},
		{"two TZIDs", strings.Replace(std(), "TZID:Test", "TZID:Test\nTZID:Other", 1),
			[]string{"VTIMEZONE (line 1):", "TZID"}},
		{"empty TZID", strings.Replace(std(), "TZID:Test", "TZID:", 1), []string{"VTIMEZONE (line 1):", "TZID"}},
		{"no observance", vtzText("Test", "X-FOO:bar"), []string{"VTIMEZONE Test:", "observance"}},
		{"no DTSTART", vtzText("Test", "BEGIN:STANDARD\nTZOFFSETFROM:+0100\nTZOFFSETTO:+0000\nEND:STANDARD"),
			[]string{"VTIMEZONE Test:", "DTSTART"}},
		{"two DTSTARTs", std("DTSTART:20010101T000000"), []string{"VTIMEZONE Test:", "DTSTART"}},
		{"no TZOFFSETFROM", vtzText("Test", "BEGIN:STANDARD\nDTSTART:20000101T000000\nTZOFFSETTO:+0000\nEND:STANDARD"),
			[]string{"VTIMEZONE Test:", "TZOFFSETFROM"}},
		{"two TZOFFSETFROMs", std("TZOFFSETFROM:+0100"), []string{"VTIMEZONE Test:", "TZOFFSETFROM"}},
		{"no TZOFFSETTO", vtzText("Test", "BEGIN:STANDARD\nDTSTART:20000101T000000\nTZOFFSETFROM:+0000\nEND:STANDARD"),
			[]string{"VTIMEZONE Test:", "TZOFFSETTO"}},
		{"two TZOFFSETTOs", std("TZOFFSETTO:+0000"), []string{"VTIMEZONE Test:", "TZOFFSETTO"}},
		{"two RRULEs", std("RRULE:FREQ=YEARLY", "RRULE:FREQ=YEARLY"), []string{"VTIMEZONE Test:", "RRULE"}},
		{"DTSTART UTC", withStart("DTSTART:20000101T000000Z"), []string{"VTIMEZONE Test:", "DTSTART"}},
		{"DTSTART TZID", withStart("DTSTART;TZID=Europe/Paris:20000101T000000"), []string{"VTIMEZONE Test:", "DTSTART", "TZID"}},
		{"DTSTART DATE", withStart("DTSTART;VALUE=DATE:20000101"), []string{"VTIMEZONE Test:", "DTSTART"}},
		{"DTSTART bare DATE", withStart("DTSTART:20000101"), []string{"VTIMEZONE Test:", "DTSTART"}},
		{"DTSTART PERIOD", withStart("DTSTART;VALUE=PERIOD:20000101T000000/PT1H"), []string{"VTIMEZONE Test:", "DTSTART"}},
		{"DTSTART bad", withStart("DTSTART:20001301T000000"), []string{"VTIMEZONE Test:", "DTSTART"}},
		{"RDATE UTC", std("RDATE:20010101T000000Z"), []string{"VTIMEZONE Test:", "RDATE"}},
		{"RDATE TZID", std("RDATE;TZID=Europe/Paris:20010101T000000"), []string{"VTIMEZONE Test:", "RDATE", "TZID"}},
		{"RDATE DATE", std("RDATE;VALUE=DATE:20010101"), []string{"VTIMEZONE Test:", "RDATE"}},
		{"RDATE PERIOD", std("RDATE;VALUE=PERIOD:20010101T000000/PT1H"), []string{"VTIMEZONE Test:", "RDATE"}},
		{"RDATE bare PERIOD", std("RDATE:20010101T000000/20010101T010000"), []string{"VTIMEZONE Test:", "RDATE"}},
		{"UNTIL local", std("RRULE:FREQ=YEARLY;UNTIL=20300101T000000"), []string{"VTIMEZONE Test:", "UNTIL"}},
		{"UNTIL date", std("RRULE:FREQ=YEARLY;UNTIL=20300101"), []string{"VTIMEZONE Test:", "UNTIL"}},
		{"offset +2400", withOffsets("+0100", "+2400"), []string{"VTIMEZONE Test:", "TZOFFSETTO"}},
		{"offset -240000", withOffsets("-240000", "+0000"), []string{"VTIMEZONE Test:", "TZOFFSETFROM"}},
		{"offset +0060", withOffsets("+0100", "+0060"), []string{"VTIMEZONE Test:", "TZOFFSETTO"}},
		{"offset +000060", withOffsets("+000060", "+0000"), []string{"VTIMEZONE Test:", "TZOFFSETFROM"}},
		{"offset -0000", withOffsets("+0100", "-0000"), []string{"VTIMEZONE Test:", "TZOFFSETTO"}},
		{"offset -000000", withOffsets("-000000", "+0100"), []string{"VTIMEZONE Test:", "TZOFFSETFROM"}},
		{"offset no sign", withOffsets("0100", "+0000"), []string{"VTIMEZONE Test:", "TZOFFSETFROM"}},
		{"offset short", withOffsets("+010", "+0000"), []string{"VTIMEZONE Test:", "TZOFFSETFROM"}},
		{"FREQ MONTHLY", std("RRULE:FREQ=MONTHLY;BYDAY=1SU"), []string{"VTIMEZONE Test:", "FREQ"}},
		{"FREQ DAILY", std("RRULE:FREQ=DAILY"), []string{"VTIMEZONE Test:", "FREQ"}},
		{"inline DTSTART", std("RRULE:FREQ=YEARLY;DTSTART=20000101T000000"), []string{"VTIMEZONE Test:", "DTSTART"}},
		{"BYEASTER", std("RRULE:FREQ=YEARLY;BYEASTER=0"), []string{"VTIMEZONE Test:", "BYEASTER"}},
		{"unknown part", std("RRULE:FREQ=YEARLY;X-FOO=1"), []string{"VTIMEZONE Test:", "X-FOO"}},
		{"strict conformance", std("RRULE:FREQ=YEARLY;COUNT=2;UNTIL=20300101T000000Z"), []string{"VTIMEZONE Test:", "RRULE"}},
		{"list over 64", std("RRULE:FREQ=YEARLY;BYMONTH=" + repeatList("1", 65)), []string{"VTIMEZONE Test:", "BYMONTH", "64"}},
		{"time product over 24", std("RRULE:FREQ=YEARLY;BYHOUR=1,2,3,4,5;BYMINUTE=0,1,2,3,4"),
			[]string{"VTIMEZONE Test:", "BYHOUR", "24"}},
		{"TZNAME control", std("TZNAME:A\x01B"), []string{"VTIMEZONE Test:", "TZNAME"}},
		{"TZNAME escaped newline", std(`TZNAME:A\nB`), []string{"VTIMEZONE Test:", "TZNAME"}},
		{"nested component", vtzText("Test", "BEGIN:STANDARD\nDTSTART:20000101T000000\nTZOFFSETFROM:+0100\nTZOFFSETTO:+0000\nEND:STANDARD\nBEGIN:X-OTHER\nEND:X-OTHER"),
			[]string{"VTIMEZONE"}},
		{"malformed line", std("no colon or name"), []string{"VTIMEZONE Test:"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// The structural pass rejects some shapes before the reader;
			// compile the block directly where it allows them.
			_, zones, _, err := splitComponents(logicalLines(c.text))
			if err == nil {
				_, err = compileZones(zones)
			}
			wantErr(t, err, c.parts...)
			if _, perr := ParseVTimezone(c.text); perr == nil {
				t.Fatal("ParseVTimezone accepted it")
			}
		})
	}
}

func repeatList(v string, n int) string {
	return strings.TrimSuffix(strings.Repeat(v+",", n), ",")
}

// Unknown properties at both levels are ignored.
func TestVTimezoneIgnoredProperties(t *testing.T) {
	plain := vtzText("Ignored", usStandard, usDaylight)
	noisy := strings.Join([]string{
		"BEGIN:VTIMEZONE",
		"LAST-MODIFIED:20200101T000000Z",
		"TZID:Ignored",
		"TZURL:http://example.com/tz",
		"TZUNTIL:20300101T000000Z",
		"TZID-ALIAS-OF:Other",
		"X-LIC-LOCATION:Somewhere",
		"COMMENT:a comment",
		strings.Replace(usStandard, "TZNAME:EST", "TZNAME:EST\nTZNAME;LANGUAGE=fr:HNE\nCOMMENT:x\nX-FOO;X-P=1:y", 1),
		usDaylight,
		"END:VTIMEZONE",
	}, "\n")
	a, b := mustTZif(t, plain), mustTZif(t, noisy)
	if fmt.Sprint(a) != fmt.Sprint(b) {
		t.Fatal("ignored properties changed the compiled zone")
	}
}

func TestVTimezoneTZID(t *testing.T) {
	for _, c := range []struct{ written, want string }{
		{`Foo\,Bar`, "Foo,Bar"},
		{`A\;B\\C`, "A;B\\C"},
		{"/Example/Zone", "/Example/Zone"},
		{"Eastern Standard Time", "Eastern Standard Time"},
		{"case-Kept", "case-Kept"},
	} {
		loc := mustZone(t, vtzText(c.written, usStandard, usDaylight))
		if loc.String() != c.want {
			t.Errorf("TZID:%s: name %q, want %q", c.written, loc.String(), c.want)
		}
	}
	// A TZID with parameters.
	loc := mustZone(t, strings.Replace(vtzText("X", usStandard), "TZID:X", "TZID;X-P=1:Param Zone", 1))
	if loc.String() != "Param Zone" {
		t.Fatalf("name %q", loc.String())
	}
}

// ParseVTimezone rejects a TZID that no TZID parameter can hold: one with a
// double quote or a control character other than a tab. A rule in such a
// location would write text that cannot be read back. Set parsing does not
// register such a zone, so no rule resolves to it, and the rest of the text
// still parses.
func TestParseVTimezoneTZIDNotWritable(t *testing.T) {
	for _, written := range []string{`A"B`, `A""B`, `Line\nBreak`, "Ctl\x01X", "Del\x7fX"} {
		text := vtzText(written, usStandard, usDaylight)
		if loc, err := ParseVTimezone(text); err == nil {
			t.Errorf("TZID:%q: accepted as %q", written, loc.String())
		} else if !strings.Contains(err.Error(), "TZID") {
			t.Errorf("TZID:%q: error %q does not name the TZID", written, err)
		}
		set, err := StrToRRuleSet(text + "\nDTSTART:20200101T000000Z\nRRULE:FREQ=DAILY;COUNT=2")
		if err != nil {
			t.Errorf("TZID:%q in set text: %v", written, err)
		} else if n := len(set.All()); n != 2 {
			t.Errorf("TZID:%q in set text: %d occurrences, want 2", written, n)
		}
	}
	// A quoted parameter that names the unregistered zone does not resolve
	// to it.
	text := vtzText(`A""B`, usStandard, usDaylight) + "\nDTSTART;TZID=\"A\"\"B\":20200101T000000\nRRULE:FREQ=DAILY;COUNT=2"
	if set, err := StrToRRuleSet(text); err == nil {
		t.Errorf("TZID=\"A\"\"B\" resolved to the VTIMEZONE: %q", set.String())
	}
	// Names with a tab, ';', ':' or ',' stay valid, and rules in them read
	// back.
	for _, written := range []string{"Tab\tX", `A\;B`, "A:B", `A\,B`} {
		loc := mustZone(t, vtzText(written, usStandard, usDaylight))
		r, err := NewRRule(ROption{Freq: DAILY, Count: 2, Dtstart: time.Date(2020, 7, 1, 9, 0, 0, 0, loc)})
		if err != nil {
			t.Fatal(err)
		}
		p := Parser{Resolver: TZIDResolverFunc(func(name string) (*time.Location, error) {
			if name == loc.String() {
				return loc, nil
			}
			return nil, fmt.Errorf("unknown %q", name)
		})}
		back, err := p.RRule(r.String())
		if err != nil {
			t.Errorf("TZID:%q: %q does not read back: %v", written, r.String(), err)
		} else if back.String() != r.String() || !back.All()[0].Equal(r.All()[0]) {
			t.Errorf("TZID:%q: read back as %q", written, back.String())
		}
	}
}

// ---------------------------------------------------------------------------
// Offsets and ties.

// An onset is converted to UTC with its own TZOFFSETFROM.
func TestVTimezoneOnsetUsesFrom(t *testing.T) {
	loc := mustZone(t, vtzText("From", obsText("DAYLIGHT", "20200308T020000", "-0500", "-0400", "TZNAME:EDT")))
	// 02:00 at -05:00 is 07:00 UTC; with TZOFFSETTO it would be 06:00.
	wantZoneAt(t, loc, time.Date(2020, 3, 8, 6, 30, 0, 0, time.UTC), "-0500", -5*3600)
	wantZoneAt(t, loc, time.Date(2020, 3, 8, 6, 59, 59, 0, time.UTC), "-0500", -5*3600)
	wantZoneAt(t, loc, time.Date(2020, 3, 8, 7, 0, 0, 0, time.UTC), "EDT", -4*3600)
}

func TestVTimezoneSourceOrder(t *testing.T) {
	skipSlowCompile(t)
	a := mustTZif(t, vtzText("Order", usStandard, usDaylight))
	b := mustTZif(t, vtzText("Order", usDaylight, usStandard))
	if fmt.Sprint(a) != fmt.Sprint(b) {
		t.Fatal("STANDARD first and DAYLIGHT first differ")
	}
	// A history zone with finite observances, shuffled.
	obs := []string{
		obsText("STANDARD", "19181027T020000", "-0400", "-0500", "RRULE:FREQ=YEARLY;BYMONTH=10;BYDAY=-1SU;UNTIL=19200131T070000Z", "TZNAME:EST"),
		obsText("DAYLIGHT", "19180331T020000", "-0500", "-0400", "RRULE:FREQ=YEARLY;BYMONTH=3;BYDAY=-1SU;UNTIL=19190330T070000Z", "TZNAME:EDT"),
		obsText("DAYLIGHT", "19420209T020000", "-0500", "-0400", "TZNAME:EWT"),
		obsText("DAYLIGHT", "19450814T190000", "-0400", "-0400", "TZNAME:EPT"),
		obsText("STANDARD", "19450930T020000", "-0400", "-0500", "RDATE:19740101T020000", "TZNAME:EST"),
		obsText("DAYLIGHT", "19740106T020000", "-0500", "-0400", "RDATE:19750223T020000", "TZNAME:EDT"),
		usStandard, usDaylight,
	}
	want := mustTZif(t, vtzText("History", obs...))
	checkRef(t, vtzText("History", obs...))
	rng := rand.New(rand.NewSource(1))
	for i := 0; i < 5; i++ {
		shuffled := append([]string(nil), obs...)
		rng.Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
		if got := mustTZif(t, vtzText("History", shuffled...)); fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("shuffle %d differs", i)
		}
	}
}

func TestVTimezoneTies(t *testing.T) {
	// Identical simultaneous onsets count once.
	one := mustTZif(t, vtzText("Tie", usStandard, usDaylight))
	two := mustTZif(t, vtzText("Tie", usStandard, usDaylight, usStandard))
	if fmt.Sprint(one) != fmt.Sprint(two) {
		t.Fatal("a duplicate observance changed the zone")
	}
	// Conflicting simultaneous onsets are an error naming both DTSTART lines.
	conflict := vtzText("Tie",
		obsText("STANDARD", "20000101T000000", "+0100", "+0000"),
		obsText("STANDARD", "20200101T000000", "+0100", "+0000"),
		obsText("DAYLIGHT", "20200101T000000", "+0100", "+0200"))
	_, _, err := zoneTZif(t, conflict)
	wantErr(t, err, "VTIMEZONE Tie:", "lines 9 and 14")
	// Tied earliest onsets with different TZOFFSETFROM, in both orders.
	a := obsText("STANDARD", "20000101T000000", "+0100", "+0000")
	b := obsText("STANDARD", "20000101T010000", "+0200", "+0000")
	for _, text := range []string{vtzText("Tie", a, b), vtzText("Tie", b, a)} {
		_, _, err := zoneTZif(t, text)
		wantErr(t, err, "VTIMEZONE Tie:", "TZOFFSETFROM")
	}
}

// A TZOFFSETFROM that differs from the offset in force is read as written,
// with no transition invented.
func TestVTimezoneChainMismatch(t *testing.T) {
	text := vtzText("Chain",
		obsText("STANDARD", "20000101T000000", "+0000", "+0100", "TZNAME:ONE"),
		obsText("DAYLIGHT", "20000601T000000", "+0000", "+0200", "TZNAME:TWO"))
	d := mustTZif(t, text)
	if len(d.trans) != 2 {
		t.Fatalf("%d transitions, want 2", len(d.trans))
	}
	if want := time.Date(2000, 6, 1, 0, 0, 0, 0, time.UTC).Unix(); d.trans[1].at != want {
		t.Fatalf("second onset at %v", time.Unix(d.trans[1].at, 0).UTC())
	}
	checkRef(t, text)
}

func TestVTimezoneOffsetSeconds(t *testing.T) {
	loc := mustZone(t, vtzText("Seconds", obsText("STANDARD", "19000101T000000", "+055320", "+053328")))
	wantZoneAt(t, loc, time.Date(1950, 1, 1, 0, 0, 0, 0, time.UTC), "+053328", 5*3600+33*60+28)
	wantZoneAt(t, loc, time.Date(1890, 1, 1, 0, 0, 0, 0, time.UTC), "+055320", 5*3600+53*60+20)
	loc = mustZone(t, vtzText("Negative", obsText("STANDARD", "19000101T000000", "-001530", "-0100")))
	wantZoneAt(t, loc, time.Date(1890, 1, 1, 0, 0, 0, 0, time.UTC), "-001530", -(15*60 + 30))
}

// ---------------------------------------------------------------------------
// Type 0.

func TestVTimezoneTypeZero(t *testing.T) {
	// The earliest onset is STANDARD: the time before it was daylight time.
	d := mustTZif(t, vtzText("T0", usStandard, obsText("DAYLIGHT", "19710314T020000", "-0500", "-0400",
		"RRULE:FREQ=YEARLY;BYMONTH=3;BYDAY=2SU", "TZNAME:EDT")))
	if want := (zoneType{offset: -4 * 3600, isDST: true, name: "-0400"}); d.types[0] != want {
		t.Fatalf("type 0 %+v, want %+v", d.types[0], want)
	}
	// The earliest onset is DAYLIGHT.
	d = mustTZif(t, vtzText("T0", usStandard, usDaylight))
	if want := (zoneType{offset: -5 * 3600, isDST: false, name: "-0500"}); d.types[0] != want {
		t.Fatalf("type 0 %+v, want %+v", d.types[0], want)
	}
	for _, tr := range d.trans {
		if tr.typ == 0 {
			t.Fatal("a transition refers to type 0")
		}
	}
	// A later return to type 0's tuple gets its own type.
	back := vtzText("Back",
		obsText("STANDARD", "20000101T000000", "+0100", "+0000"),
		obsText("DAYLIGHT", "20000601T000000", "+0000", "+0100"))
	d = mustTZif(t, back)
	if d.types[0] != (zoneType{offset: 3600, isDST: true, name: "+0100"}) {
		t.Fatalf("type 0 %+v", d.types[0])
	}
	if len(d.trans) != 2 || d.trans[1].typ == 0 || d.types[d.trans[1].typ] != d.types[0] {
		t.Fatalf("transitions %v types %v", d.trans, d.types)
	}
	loc := checkRef(t, back)
	wantZoneAt(t, loc, time.Date(1999, 1, 1, 0, 0, 0, 0, time.UTC), "+0100", 3600)
}

// A tie between kinds at the earliest instant: STANDARD decides. Compiling
// rejects such a tie, since the two tuples differ in their DST flag, so the
// rule is checked on the helper directly.
func TestVTimezoneTypeZeroTie(t *testing.T) {
	obs := []observance{{daylight: true, from: 3600}, {daylight: false, from: 3600}}
	for _, group := range [][]rawOnset{{{0, 0}, {0, 1}}, {{0, 1}, {0, 0}}} {
		got, err := typeZero(obs, group)
		if err != nil {
			t.Fatal(err)
		}
		if got != (zoneTuple{offset: 3600, dst: true, name: "+0100"}) {
			t.Fatalf("type 0 %+v", got)
		}
	}
	got, err := typeZero(obs[:1], []rawOnset{{0, 0}})
	if err != nil || got.dst {
		t.Fatalf("DAYLIGHT alone: %+v %v", got, err)
	}
	if _, err := typeZero([]observance{{from: 0}, {from: 3600}}, []rawOnset{{0, 0}, {0, 1}}); err == nil {
		t.Fatal("tied earliest onsets with different TZOFFSETFROM accepted")
	}
}

// ---------------------------------------------------------------------------
// Onsets.

func TestVTimezoneOutlook(t *testing.T) {
	skipSlowCompile(t)
	loc := checkRef(t, outlookEastern)
	if loc.String() != "Eastern Standard Time" {
		t.Fatalf("name %q", loc.String())
	}
	_, off := zoneAt(loc, 2025, 3, 8, 12, 0, 0)
	if off != -5*3600 {
		t.Fatalf("2025-03-08: %d", off)
	}
	_, off = zoneAt(loc, 2025, 3, 10, 12, 0, 0)
	if off != -4*3600 {
		t.Fatalf("2025-03-10: %d", off)
	}
	// The first onset is the first rule occurrence (1601-03-11), not DTSTART.
	d := mustTZif(t, outlookEastern)
	if first := time.Unix(d.trans[0].at, 0).UTC(); !first.Equal(time.Date(1601, 3, 11, 7, 0, 0, 0, time.UTC)) {
		t.Fatalf("first transition %v", first)
	}
	wantZoneAt(t, loc, time.Date(1601, 1, 1, 12, 0, 0, 0, time.UTC), "-0500", -5*3600)
}

func TestVTimezoneDtstartWithoutRule(t *testing.T) {
	loc := checkRef(t, vtzText("Once",
		obsText("STANDARD", "19000101T000000", "+0019", "+0100", "TZNAME:CET")))
	wantZoneAt(t, loc, time.Date(1899, 12, 31, 23, 40, 59, 0, time.UTC), "+0019", 19*60)
	wantZoneAt(t, loc, time.Date(1899, 12, 31, 23, 41, 0, 0, time.UTC), "CET", 3600)
}

// An onset exactly at the UTC UNTIL is included; one second later is not.
func TestVTimezoneUntilInclusive(t *testing.T) {
	text := func(until string) string {
		return vtzText("Until",
			obsText("STANDARD", "19991031T020000", "-0400", "-0500", "RRULE:FREQ=YEARLY;BYMONTH=10;BYDAY=-1SU", "TZNAME:EST"),
			obsText("DAYLIGHT", "20000402T020000", "-0500", "-0400", "RRULE:FREQ=YEARLY;BYMONTH=4;BYDAY=1SU;UNTIL="+until, "TZNAME:EDT"))
	}
	// 2002-04-07 02:00 at -05:00 is 07:00 UTC.
	at := time.Date(2002, 4, 7, 7, 0, 0, 0, time.UTC)
	loc := checkRef(t, text("20020407T070000Z"))
	wantZoneAt(t, loc, at, "EDT", -4*3600)
	loc = checkRef(t, text("20020407T065959Z"))
	wantZoneAt(t, loc, at, "EST", -5*3600)
}

func TestVTimezoneCount(t *testing.T) {
	text := vtzText("Count",
		obsText("STANDARD", "20001029T020000", "-0400", "-0500", "RRULE:FREQ=YEARLY;BYMONTH=10;BYDAY=-1SU;COUNT=3"),
		obsText("DAYLIGHT", "20000402T020000", "-0500", "-0400", "RRULE:FREQ=YEARLY;BYMONTH=4;BYDAY=1SU;COUNT=3"))
	if n := len(rawOnsets(t, text)); n != 6 {
		t.Fatalf("%d onsets, want 6", n)
	}
	loc := checkRef(t, text)
	wantZoneAt(t, loc, time.Date(2010, 1, 1, 0, 0, 0, 0, time.UTC), "-0500", -5*3600)
}

// RDATEs are onsets whatever UNTIL and COUNT say.
func TestVTimezoneRdates(t *testing.T) {
	text := vtzText("Rdates",
		obsText("STANDARD", "20001029T020000", "-0400", "-0500",
			"RRULE:FREQ=YEARLY;BYMONTH=10;BYDAY=-1SU;UNTIL=20021027T060000Z",
			"RDATE:19951029T020000,20051030T020000", "RDATE:20011028T020000", "TZNAME:EST"),
		obsText("DAYLIGHT", "20000402T020000", "-0500", "-0400",
			"RRULE:FREQ=YEARLY;BYMONTH=4;BYDAY=1SU;COUNT=3", "RDATE:19950402T020000,20050403T020000", "TZNAME:EDT"))
	got := rawOnsets(t, text)
	var std []string
	for _, on := range got {
		if on.Month() == 10 {
			std = append(std, on.Format("2006-01-02"))
		}
	}
	// The rule gives 2000, 2001 and 2002; RDATE 2001 equals a rule
	// occurrence and is recorded twice, then collapses in the timeline.
	if want := "[1995-10-29 2000-10-29 2001-10-28 2001-10-28 2002-10-27 2005-10-30]"; fmt.Sprint(std) != want {
		t.Fatalf("STANDARD onsets %v, want %s", std, want)
	}
	loc := checkRef(t, text)
	wantZoneAt(t, loc, time.Date(2005, 11, 1, 0, 0, 0, 0, time.UTC), "EST", -5*3600)
	wantZoneAt(t, loc, time.Date(1995, 5, 1, 0, 0, 0, 0, time.UTC), "EDT", -4*3600)
}

func TestVTimezoneFiniteObservances(t *testing.T) {
	// DTSTART only, and RDATE only (DTSTART plus RDATEs, no RRULE).
	checkRef(t, vtzText("Finite",
		obsText("STANDARD", "19200101T000000", "+0030", "+0100"),
		obsText("DAYLIGHT", "19400101T000000", "+0100", "+0200", "RDATE:19410101T000000,19420101T000000"),
		obsText("STANDARD", "19400601T000000", "+0200", "+0100", "RDATE:19410601T000000")))
	// A never-matching yearly rule beside a productive observance compiles.
	loc := checkRef(t, vtzText("Never",
		obsText("DAYLIGHT", "20000101T000000", "+0100", "+0200", "RRULE:FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=30"),
		obsText("STANDARD", "20000101T000000", "+0200", "+0100")))
	wantZoneAt(t, loc, time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC), "+0100", 3600)
	// Only empty observances: no onset.
	_, _, err := zoneTZif(t, vtzText("Empty",
		obsText("DAYLIGHT", "20000101T000000", "+0100", "+0200", "RRULE:FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=30")))
	wantErr(t, err, "VTIMEZONE Empty:", "no onset")
}

// ---------------------------------------------------------------------------
// Horizon.

func TestVTimezoneHorizon(t *testing.T) {
	d := mustTZif(t, vtzText("Open", usStandard, usDaylight))
	last := time.Unix(d.trans[len(d.trans)-1].at, 0).UTC()
	if last.Year() != 9999 {
		t.Fatalf("last transition %v, want one in 9999", last)
	}
	loc := mustZone(t, vtzText("Open", usStandard, usDaylight))
	wantZoneAt(t, loc, time.Date(9999, 7, 1, 0, 0, 0, 0, time.UTC), "EDT", -4*3600)
	wantZoneAt(t, loc, time.Date(9999, 12, 1, 0, 0, 0, 0, time.UTC), "EST", -5*3600)
}

// The range end: a change at local 10000-01-01 00:30 in a zone east of UTC
// would apply from 9999-12-31 22:30 UTC, but local year 10000 is not
// expanded, so the compiled zone's range ends at 9999-12-31 00:00 UTC and the
// old offset stays.
func TestVTimezoneHorizonRangeEnd(t *testing.T) {
	skipSlowCompile(t)
	text := vtzText("East",
		obsText("STANDARD", "19700101T003000", "+0200", "+0100", "RRULE:FREQ=YEARLY;BYMONTH=1;BYMONTHDAY=1", "TZNAME:ONE"),
		obsText("DAYLIGHT", "19700701T003000", "+0100", "+0200", "RRULE:FREQ=YEARLY;BYMONTH=7;BYMONTHDAY=1", "TZNAME:TWO"))
	loc := checkRef(t, text)
	wantZoneAt(t, loc, time.Date(9999, 12, 31, 23, 0, 0, 0, time.UTC), "TWO", 2*3600)
	wantZoneAt(t, loc, time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC), "TWO", 2*3600)
	// No crash at the end of Go's supported times either.
	_ = time.Date(9999, 12, 31, 23, 59, 59, 0, loc).String()
}

// ---------------------------------------------------------------------------
// Zero instants: Go's zero time is a sentinel for NewRRule.

func TestVTimezoneZeroInstants(t *testing.T) {
	cases := []struct{ name, zero, later string }{
		{"DTSTART zero",
			obsText("STANDARD", "00010101T000000", "+0000", "+0100", "RRULE:FREQ=YEARLY;COUNT=3"),
			obsText("STANDARD", "00010102T000000", "+0000", "+0100", "RRULE:FREQ=YEARLY;COUNT=3")},
		{"DTSTART zero at an offset",
			obsText("STANDARD", "00010101T010000", "+0100", "+0000", "RRULE:FREQ=YEARLY;COUNT=2"),
			obsText("STANDARD", "00010102T010000", "+0100", "+0000", "RRULE:FREQ=YEARLY;COUNT=2")},
		{"UNTIL zero",
			obsText("STANDARD", "00000101T000000", "+0000", "+0100", "RRULE:FREQ=YEARLY;UNTIL=00010101T000000Z"),
			obsText("STANDARD", "00000102T000000", "+0000", "+0100", "RRULE:FREQ=YEARLY;UNTIL=00010102T000000Z")},
		{"DTSTART zero, UNTIL one second later",
			obsText("STANDARD", "00010101T000000", "+0000", "+0100", "RRULE:FREQ=YEARLY;UNTIL=00010101T000001Z"),
			obsText("STANDARD", "00010102T000000", "+0000", "+0100", "RRULE:FREQ=YEARLY;UNTIL=00010102T000001Z")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			zero := rawOnsets(t, vtzText("Z", c.zero))
			later := rawOnsets(t, vtzText("Z", c.later))
			if len(zero) == 0 || len(zero) != len(later) {
				t.Fatalf("onsets %v and %v", zero, later)
			}
			for i := range zero {
				if !zero[i].AddDate(0, 0, 1).Equal(later[i]) && !zero[i].Add(24*time.Hour).Equal(later[i]) {
					t.Fatalf("onset %d: %v, one day later %v", i, zero[i], later[i])
				}
			}
		})
	}
}

// ---------------------------------------------------------------------------
// Zone profile.

func TestVTimezoneProfileJump(t *testing.T) {
	// Apia, December 2011: a jump of exactly 24 hours, from type 0.
	loc := checkRef(t, vtzText("Apia", obsText("STANDARD", "20111230T000000", "+1200", "-1200")))
	wantZoneAt(t, loc, time.Date(2011, 12, 29, 11, 59, 59, 0, time.UTC), "+1200", 12*3600)
	_, _, err := zoneTZif(t, vtzText("Apia", obsText("STANDARD", "20111230T000000", "+1200", "-120001")))
	wantErr(t, err, "VTIMEZONE Apia:", "24 hours", "2011-12-29T12:00:00Z")
	// Between transitions too.
	ok := vtzText("Jump",
		obsText("STANDARD", "20000101T000000", "+0000", "-1100"),
		obsText("DAYLIGHT", "20000201T000000", "-1100", "+1300"))
	checkRef(t, ok)
	_, _, err = zoneTZif(t, vtzText("Jump",
		obsText("STANDARD", "20000101T000000", "+0000", "-1100"),
		obsText("DAYLIGHT", "20000201T000000", "-1100", "+130001")))
	wantErr(t, err, "VTIMEZONE Jump:", "24 hours")
}

func TestVTimezoneProfileSpacing(t *testing.T) {
	text := func(second string) string {
		return vtzText("Spacing",
			obsText("STANDARD", "20000101T000000", "+0100", "+0000"),
			obsText("DAYLIGHT", "20000103T2300"+second, "+0000", "+0100"))
	}
	_, _, err := zoneTZif(t, text("00"))
	wantErr(t, err, "VTIMEZONE Spacing:", "72 hours", "1999-12-31T23:00:00Z", "2000-01-03T23:00:00Z")
	checkRef(t, text("01"))
}

// ---------------------------------------------------------------------------
// Limits.

// padTo adds COMMENT lines to a VTIMEZONE so its lines hold exactly total
// bytes.
func padTo(t *testing.T, text string, total int) string {
	t.Helper()
	base := 0
	for _, line := range strings.Split(text, "\n") {
		base += len(line)
	}
	need := total - base
	var pad []string
	for need > 0 {
		n := 8000
		if need-n < 10 && need > n {
			n = need - 10
		}
		if n > need {
			n = need
		}
		if n < 9 {
			t.Fatalf("cannot pad %d bytes", n)
		}
		pad = append(pad, "COMMENT:"+strings.Repeat("x", n-8))
		need -= n
	}
	return strings.Replace(text, "\nEND:VTIMEZONE", "\n"+strings.Join(pad, "\n")+"\nEND:VTIMEZONE", 1)
}

func compileText(t testing.TB, text string) error {
	t.Helper()
	// The size limits apply as the components are read, so a size error can
	// come from the structural pass.
	if _, _, _, err := splitComponents(logicalLines(text)); err != nil {
		return err
	}
	_, _, err := zoneTZif(t, text)
	return err
}

func TestVTimezoneLimitBytes(t *testing.T) {
	base := vtzText("Bytes", usStandard, usDaylight)
	if err := compileText(t, padTo(t, base, maxZoneBytes)); err != nil {
		t.Fatalf("at the limit: %v", err)
	}
	wantErr(t, compileText(t, padTo(t, base, maxZoneBytes+1)), "VTIMEZONE (line 1):", "bytes")
}

func TestVTimezoneLimitLine(t *testing.T) {
	line := func(n int) string { return "COMMENT:" + strings.Repeat("x", n-8) }
	if err := compileText(t, vtzText("Line", usStandard, line(maxZoneLine))); err != nil {
		t.Fatalf("at the limit: %v", err)
	}
	wantErr(t, compileText(t, vtzText("Line", usStandard, line(maxZoneLine+1))), "VTIMEZONE (line 1):", "line 10", "bytes")
}

func TestVTimezoneLimitObservances(t *testing.T) {
	build := func(n int) string {
		var obs []string
		start := time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)
		for i := 0; i < n; i++ {
			obs = append(obs, obsText("STANDARD", start.AddDate(0, 0, 4*i).Format(LocalDateTimeFormat), "+0000", "+0100"))
		}
		return vtzText("Obs", obs...)
	}
	if err := compileText(t, build(maxObservances)); err != nil {
		t.Fatalf("at the limit: %v", err)
	}
	wantErr(t, compileText(t, build(maxObservances+1)), "VTIMEZONE Obs:", "observances", "1000")
}

func TestVTimezoneLimitRdates(t *testing.T) {
	build := func(n int) string {
		var lines []string
		var vals []string
		start := time.Date(1800, 1, 1, 0, 0, 0, 0, time.UTC)
		for i := 0; i < n; i++ {
			vals = append(vals, start.AddDate(0, 0, 4*i).Format(LocalDateTimeFormat))
			if len(vals) == 400 || i == n-1 {
				lines = append(lines, "RDATE:"+strings.Join(vals, ","))
				vals = nil
			}
		}
		half := len(lines) / 2
		return vtzText("Rdate",
			obsText("STANDARD", "17990101T000000", "+0000", "+0100", lines[:half]...),
			obsText("DAYLIGHT", "17980101T000000", "+0000", "+0100", lines[half:]...))
	}
	if err := compileText(t, build(maxZoneRdates)); err != nil {
		t.Fatalf("at the limit: %v", err)
	}
	wantErr(t, compileText(t, build(maxZoneRdates+1)), "VTIMEZONE Rdate:", "RDATE", "10000")
}

func TestVTimezoneLimitRuleParts(t *testing.T) {
	rule := func(r string) string {
		return vtzText("Parts", usDaylight, obsText("STANDARD", "19701101T020000", "-0400", "-0500", r))
	}
	months := func(n int) string {
		var v []string
		for i := 0; i < n; i++ {
			v = append(v, strconv.Itoa(10+i%3))
		}
		return strings.Join(v, ",")
	}
	if err := compileText(t, rule("RRULE:FREQ=YEARLY;BYDAY=1SU;COUNT=3;BYMONTH="+months(maxRuleList))); err != nil {
		t.Fatalf("at the limit: %v", err)
	}
	wantErr(t, compileText(t, rule("RRULE:FREQ=YEARLY;BYDAY=1SU;COUNT=3;BYMONTH="+months(maxRuleList+1))),
		"VTIMEZONE Parts:", "BYMONTH", "64")
	if err := compileText(t, rule("RRULE:FREQ=YEARLY;BYMONTH=11;BYDAY=1SU;COUNT=1;BYHOUR=1,2,3,4,5,6;BYMINUTE=0,10,20,30")); err != nil {
		t.Fatalf("product 24: %v", err)
	}
	wantErr(t, compileText(t, rule("RRULE:FREQ=YEARLY;BYMONTH=11;BYDAY=1SU;COUNT=1;BYHOUR=1,2,3,4,5;BYMINUTE=0,10,20,30,40")),
		"VTIMEZONE Parts:", "BYHOUR × BYMINUTE × BYSECOND", "24")
}

func TestVTimezoneLimitRawOnsets(t *testing.T) {
	daily := func(count int) string {
		return vtzText("Raw", obsText("STANDARD", "20000101T000000", "+0000", "+0100",
			"RRULE:FREQ=YEARLY;BYDAY=MO,TU,WE,TH,FR,SA,SU;COUNT="+strconv.Itoa(count)))
	}
	if err := compileText(t, daily(maxRawOnsets)); err != nil {
		t.Fatalf("at the limit: %v", err)
	}
	wantErr(t, compileText(t, daily(maxRawOnsets+1)), "VTIMEZONE Raw:", "raw onsets", "100000")
}

// distinctTypes builds a zone whose transitions have n distinct tuples (all
// named A): with type 0, n+1 TZif types.
func distinctTypes(n int) string {
	var obs []string
	start := time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 1; i <= n; i++ {
		obs = append(obs, obsText("STANDARD", start.AddDate(0, 0, 4*i).Format(LocalDateTimeFormat), "+0000",
			fmt.Sprintf("+00%02d%02d", i/60, i%60), "TZNAME:A"))
	}
	return vtzText("Types", obs...)
}

func TestVTimezoneLimitTypes(t *testing.T) {
	d := mustTZif(t, distinctTypes(maxZoneTypes))
	if len(d.types) != 256 {
		t.Fatalf("%d types", len(d.types))
	}
	wantErr(t, compileText(t, distinctTypes(maxZoneTypes+1)), "VTIMEZONE Types:", "zone types", "255")
}

func TestVTimezoneLimitAbbreviations(t *testing.T) {
	// Type 0's "+0000" takes 6 bytes; 49 four-letter names 245; one more
	// name fills the rest.
	build := func(last string) string {
		var obs []string
		start := time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)
		for i := 0; i < 50; i++ {
			name := fmt.Sprintf("N%03d", i)
			if i == 49 {
				name = last
			}
			obs = append(obs, obsText("STANDARD", start.AddDate(0, 0, 4*i).Format(LocalDateTimeFormat), "+0000", "+0100", "TZNAME:"+name))
		}
		return vtzText("Abbr", obs...)
	}
	if err := compileText(t, build("ABC")); err != nil {
		t.Fatalf("255 bytes: %v", err)
	}
	wantErr(t, compileText(t, build("ABCD")), "VTIMEZONE Abbr:", "abbreviation bytes", "255")
}

// countIterators counts the capped iterators f creates.
func countIterators(f func()) int {
	n := 0
	vtzIteratorCreated = func() { n++ }
	defer func() { vtzIteratorCreated = nil }()
	f()
	return n
}

// dupYearZero is n identical copies of each US observance from year 0, each
// copy costing 10,000.
func dupYearZero(tzid string, n int, extra ...string) string {
	std := obsText("STANDARD", "00001101T020000", "-0400", "-0500", "RRULE:FREQ=YEARLY;BYMONTH=11;BYDAY=1SU", "TZNAME:EST")
	day := obsText("DAYLIGHT", "00000308T020000", "-0500", "-0400", "RRULE:FREQ=YEARLY;BYMONTH=3;BYDAY=2SU", "TZNAME:EDT")
	var obs []string
	for i := 0; i < n; i++ {
		obs = append(obs, std, day)
	}
	return vtzText(tzid, append(obs, extra...)...)
}

// One more observance whose rule costs one year.
var costOne = obsText("STANDARD", "99990101T000000", "-0400", "-0500", "RRULE:FREQ=YEARLY;BYMONTH=1;BYMONTHDAY=1;COUNT=1")

func TestVTimezoneStaticCostZone(t *testing.T) {
	if err := compileText(t, dupYearZero("Cost", 2)); err != nil {
		t.Fatalf("at the limit: %v", err)
	}
	var err error
	if n := countIterators(func() { err = compileText(t, dupYearZero("Cost", 2, costOne)) }); n != 0 {
		t.Fatalf("%d iterators created before the static cost rejected the zone", n)
	}
	wantErr(t, err, "VTIMEZONE Cost:", "static cost", "40025", "40000")
}

// COUNT never shortens the static span, and BYSETPOS weighs by the rule's
// candidate days, so sparse duplicate rules are rejected before any work.
func TestVTimezoneStaticCostAdversaries(t *testing.T) {
	skipSlowCompile(t)
	sparse := obsText("STANDARD", "00000101T000000", "+0000", "+0100",
		"RRULE:FREQ=YEARLY;BYDAY=MO,TU,WE,TH,FR,SA,SU;BYSETPOS=366")
	neverCount := obsText("STANDARD", "00000101T000000", "+0000", "+0100",
		"RRULE:FREQ=YEARLY;BYMONTH=1,2,3,4,5,6,7,8,9,10,11;BYDAY=MO,TU,WE,TH,FR,SA,SU;BYSETPOS=366;COUNT=1")
	yeardays := obsText("STANDARD", "00000101T000000", "+0000", "+0100",
		"RRULE:FREQ=YEARLY;BYMONTH=1,3,4,5,6,7,8,9,10,11,12;BYYEARDAY=40,41,42,43,44,45,46,47,48,49,50,51,52,53,54,55,56,57,58,59;BYSETPOS=1;COUNT=1")
	for name, obs := range map[string]string{"sparse": sparse, "COUNT=1": neverCount, "yeardays": yeardays} {
		var err error
		if n := countIterators(func() { err = compileText(t, vtzText("Adversary", obs, obs)) }); n != 0 {
			t.Fatalf("%s: %d iterators created", name, n)
		}
		wantErr(t, err, "VTIMEZONE Adversary:", "static cost")
	}
	// The realistic pair from 1601 compiles, with the right offsets.
	loc := checkRef(t, setposPair)
	wantZoneAt(t, loc, time.Date(2025, 3, 30, 0, 59, 59, 0, time.UTC), "CET", 3600)
	wantZoneAt(t, loc, time.Date(2025, 3, 30, 1, 0, 0, 0, time.UTC), "CEST", 2*3600)
	wantZoneAt(t, loc, time.Date(2025, 10, 26, 1, 0, 0, 0, time.UTC), "CET", 3600)
}

func TestVTimezoneWorkCap(t *testing.T) {
	skipSlowCompile(t)
	defer func(v int) { zoneWorkLimit = v }(zoneWorkLimit)
	// Per VTIMEZONE.
	zoneWorkLimit = 100000
	wantErr(t, compileText(t, vtzText("Work", usStandard, usDaylight)), "VTIMEZONE Work:", "work limit", "per VTIMEZONE")
	// Per parse: each zone fits, the sum does not.
	zoneWorkLimit = 1 << 30
	b := newParseBudget()
	text := vtzText("Work", usStandard, usDaylight)
	if _, _, err := compileTZif(zoneSource(t, text), b); err != nil {
		t.Fatal(err)
	}
	zoneWorkLimit = b.work.used * 10 / 6
	var zones []vtzSource
	for i := 0; i < 7; i++ {
		zones = append(zones, zoneSource(t, vtzText(fmt.Sprintf("Work%d", i), usStandard, usDaylight)))
	}
	if _, err := compileZones(zones[:6]); err != nil {
		t.Fatalf("six zones: %v", err)
	}
	_, err := compileZones(zones)
	wantErr(t, err, "VTIMEZONE Work6:", "work limit", "per parse")
}

func TestCompileZonesLimits(t *testing.T) {
	skipSlowCompile(t)
	cheap := func(i int) vtzSource {
		return zoneSource(t, vtzText(fmt.Sprintf("Z%d", i), obsText("STANDARD", "20000101T000000", "+0000", "+0100")))
	}
	var zones []vtzSource
	for i := 0; i < maxVTimezones+1; i++ {
		zones = append(zones, cheap(i))
	}
	locs, err := compileZones(zones[:maxVTimezones])
	if err != nil || len(locs) != maxVTimezones {
		t.Fatalf("64 zones: %d, %v", len(locs), err)
	}
	if locs["Z5"].String() != "Z5" {
		t.Fatalf("zone Z5 named %q", locs["Z5"])
	}
	_, err = compileZones(zones)
	wantErr(t, err, "VTIMEZONE", "64")

	// Duplicate TZIDs name both lines.
	dup := append([]vtzSource{}, zones[0], zones[1])
	dup[1].line = 40
	dup[1].lines = zoneSource(t, vtzText("Z0", obsText("STANDARD", "20000101T000000", "+0000", "+0100"))).lines
	dup[0].line = 3
	_, err = compileZones(dup)
	wantErr(t, err, "VTIMEZONE Z0:", "lines 3 and 40")

	// Static cost per parse: four zones at the zone limit fit, a fifth costing
	// one year does not.
	var costly []vtzSource
	for i := 0; i < 4; i++ {
		costly = append(costly, zoneSource(t, dupYearZero(fmt.Sprintf("C%d", i), 2)))
	}
	if _, err := compileZones(costly); err != nil {
		t.Fatalf("four zones at the zone limit: %v", err)
	}
	costly = append(costly, zoneSource(t, vtzText("C4", costOne)))
	var n int
	n = countIterators(func() { _, err = compileZones(costly) })
	wantErr(t, err, "VTIMEZONE C4:", "static cost", "per parse")
	if n != 4*4 {
		t.Fatalf("%d iterators, want 16 (the fifth zone's none)", n)
	}
}

// Raw onsets per parse: four zones at the zone limit fit, a fifth does not.
func TestCompileZonesRawOnsetLimit(t *testing.T) {
	if testing.Short() {
		t.Skip("slow")
	}
	daily := func(i int) vtzSource {
		return zoneSource(t, vtzText(fmt.Sprintf("D%d", i), obsText("STANDARD", "20000101T000000", "+0000", "+0100",
			"RRULE:FREQ=YEARLY;BYDAY=MO,TU,WE,TH,FR,SA,SU;COUNT="+strconv.Itoa(maxRawOnsets))))
	}
	var zones []vtzSource
	for i := 0; i < 5; i++ {
		zones = append(zones, daily(i))
	}
	if _, err := compileZones(zones[:4]); err != nil {
		t.Fatal(err)
	}
	_, err := compileZones(zones)
	wantErr(t, err, "VTIMEZONE D4:", "raw onsets", "per parse")
}

// ---------------------------------------------------------------------------
// ParseVTimezone contract.

func TestParseVTimezoneWrappers(t *testing.T) {
	bare := vtzText("Wrapped", usStandard, usDaylight)
	wrapped := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Example//EN\r\nCALSCALE:GREGORIAN\r\n" +
		strings.ReplaceAll(bare, "\n", "\r\n") + "\r\nEND:VCALENDAR\r\n"
	folded := strings.Replace(wrapped, "TZNAME:EST", "TZNA\r\n ME:EST", 1)
	for _, text := range []string{bare, bare + "\n\n", wrapped, folded, "\n" + bare} {
		loc := mustZone(t, text)
		if loc.String() != "Wrapped" {
			t.Fatalf("name %q", loc)
		}
		wantZoneAt(t, loc, time.Date(2025, 7, 1, 0, 0, 0, 0, time.UTC), "EDT", -4*3600)
	}
	for name, text := range map[string]string{
		"empty":           "",
		"no VTIMEZONE":    "BEGIN:VCALENDAR\nVERSION:2.0\nEND:VCALENDAR",
		"event":           "BEGIN:VCALENDAR\n" + bare + "\nBEGIN:VEVENT\nDTSTART:20250101T000000Z\nEND:VEVENT\nEND:VCALENDAR",
		"bare property":   "DTSTART:20250101T000000Z\n" + bare,
		"two VTIMEZONEs":  bare + "\n" + vtzText("Other", usStandard),
		"other component": "BEGIN:VCALENDAR\n" + bare + "\nBEGIN:X-THING\nEND:X-THING\nEND:VCALENDAR",
		"unbalanced":      "BEGIN:VCALENDAR\n" + bare,
		"invalid zone":    vtzText("Bad", obsText("STANDARD", "20000101T000000", "+0100", "-0000")),
	} {
		if loc, err := ParseVTimezone(text); err == nil {
			t.Errorf("%s: accepted, location %v", name, loc)
		}
	}
}

func TestParseVTimezoneConcurrent(t *testing.T) {
	text := vtzText("Concurrent", outlookStandard, outlookDaylight)
	first := mustZone(t, text)
	var wg sync.WaitGroup
	locs := make([]*time.Location, 8)
	errs := make([]error, 8)
	for i := range locs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			locs[i], errs[i] = ParseVTimezone(text)
		}(i)
	}
	wg.Wait()
	for i, loc := range locs {
		if errs[i] != nil {
			t.Fatal(errs[i])
		}
		if loc == first {
			t.Fatal("two calls returned the same location")
		}
		for _, at := range []time.Time{
			time.Date(1601, 1, 1, 0, 0, 0, 0, time.UTC),
			time.Date(2025, 3, 9, 7, 0, 0, 0, time.UTC),
			time.Date(2025, 11, 2, 6, 0, 0, 0, time.UTC),
			time.Date(9000, 6, 1, 0, 0, 0, 0, time.UTC),
		} {
			n1, o1 := at.In(first).Zone()
			n2, o2 := at.In(loc).Zone()
			if n1 != n2 || o1 != o2 {
				t.Fatalf("at %v: %s %d vs %s %d", at, n1, o1, n2, o2)
			}
		}
	}
}

// A VCALENDAR's own properties are ignored, rule lines included.
func TestParseVTimezoneIgnoresCalendarProperties(t *testing.T) {
	loc := mustZone(t, "BEGIN:VCALENDAR\nRRULE:FREQ=DAILY\nX-WR-TIMEZONE:Elsewhere\n"+vtzText("Cal", usStandard, usDaylight)+"\nEND:VCALENDAR")
	if loc.String() != "Cal" {
		t.Fatalf("name %q", loc)
	}
}

// finiteRule is the cheapest RRULE observance: one year, one onset. Each
// RRULE observance builds a rule and an iterator whatever its span, so their
// number per parse is capped.
const finiteRule = "BEGIN:STANDARD\nDTSTART:20250101T000000\nTZOFFSETFROM:+0000\nTZOFFSETTO:+0100\nRRULE:FREQ=YEARLY;UNTIL=20250101T000000Z\nEND:STANDARD"

func manyRules(tzid string, n int) string { return vtzText(tzid, repeatObs(finiteRule, n)...) }

func TestCompileZonesRuleObservanceLimit(t *testing.T) {
	if testing.Short() {
		t.Skip("slow")
	}
	// Each finite rule costs its footprint, not its one year: six zones of
	// 1,000 and a seventh of 666 fit the parse, a seventh of 667 does not.
	var zones []vtzSource
	for i := 0; i < 6; i++ {
		zones = append(zones, zoneSource(t, manyRules(fmt.Sprintf("M%d", i), maxObservances)))
	}
	under := append(zones[:6:6], zoneSource(t, manyRules("M6", 666)))
	var err error
	n := countIterators(func() { _, err = compileZones(under) })
	if err != nil || n != 6666 {
		t.Fatalf("just under the limit: %d iterators, %v", n, err)
	}
	over := append(zones[:6:6], zoneSource(t, manyRules("M6", 667)))
	n = countIterators(func() { _, err = compileZones(over) })
	wantErr(t, err, "VTIMEZONE M6:", "static cost 16008", "160008", "per parse")
	if n != 6000 {
		t.Fatalf("%d iterators; the zone over the limit must be rejected before any", n)
	}
}

// The footprint also bounds one zone of rules with long lists, whose
// iterators are the largest.
func TestVTimezoneFootprintZone(t *testing.T) {
	if err := compileText(t, vtzText("L", repeatObs(listRule, 103)...)); err != nil {
		t.Fatalf("103 list rules: %v", err)
	}
	var err error
	if n := countIterators(func() { err = compileText(t, vtzText("L", repeatObs(listRule, 104)...)) }); n != 0 {
		t.Fatalf("%d iterators before the static cost rejected the zone", n)
	}
	wantErr(t, err, "VTIMEZONE L:", "static cost 40352", "40000")
}

// ParseVTimezone accepts only an optional outer VCALENDAR holding one
// VTIMEZONE, whose STANDARD and DAYLIGHT components are its own.
func TestParseVTimezonePlacement(t *testing.T) {
	bare := vtzText("Placed", usStandard, usDaylight)
	cal := func(inner string) string { return "BEGIN:VCALENDAR\nVERSION:2.0\n" + inner + "\nEND:VCALENDAR" }
	for name, text := range map[string]string{
		"STANDARD after the VTIMEZONE":         bare + "\nBEGIN:STANDARD\nEND:STANDARD",
		"DAYLIGHT before the VTIMEZONE":        "BEGIN:DAYLIGHT\nEND:DAYLIGHT\n" + bare,
		"STANDARD in the VCALENDAR":            cal(bare + "\nBEGIN:STANDARD\nEND:STANDARD"),
		"nested VCALENDAR":                     cal("BEGIN:VCALENDAR\nEND:VCALENDAR\n" + bare),
		"VTIMEZONE in a nested VCALENDAR":      cal("BEGIN:VCALENDAR\n" + bare + "\nEND:VCALENDAR"),
		"two VCALENDARs":                       cal(bare) + "\n" + cal(""),
		"VTIMEZONE beside a VCALENDAR":         cal("") + "\n" + bare,
		"VCALENDAR in a STANDARD":              strings.Replace(bare, "TZNAME:EST", "TZNAME:EST\nBEGIN:VCALENDAR\nEND:VCALENDAR", 1),
		"VTIMEZONE as wrapper of a VCALENDAR":  "BEGIN:VTIMEZONE\nTZID:X\n" + cal(usStandard) + "\nEND:VTIMEZONE",
		"empty STANDARD at the top, lowercase": bare + "\nbegin:standard\nend:standard",
	} {
		if loc, err := ParseVTimezone(text); err == nil {
			t.Errorf("%s: accepted, location %v", name, loc)
		}
	}
	for _, text := range []string{bare, cal(bare), "begin:vcalendar\n" + bare + "\nend:vcalendar"} {
		mustZone(t, text)
	}
}

// Observance DATE-TIME values are exactly YYYYMMDDTHHMMSS (UNTIL with a
// final Z): no fractional seconds or other forms time.Parse would accept.
func TestVTimezoneDateTimeForm(t *testing.T) {
	std := func(extra ...string) string {
		return vtzText("Form", obsText("STANDARD", "20000101T000000", "+0100", "+0000", extra...))
	}
	start := func(v string) string {
		return vtzText("Form", "BEGIN:STANDARD\nDTSTART:"+v+"\nTZOFFSETFROM:+0100\nTZOFFSETTO:+0000\nEND:STANDARD")
	}
	for name, c := range map[string]struct{ text, prop string }{
		"DTSTART fraction":    {start("20250101T000000.5"), "DTSTART"},
		"DTSTART comma":       {start("20250101T000000,5"), "DTSTART"},
		"DTSTART lowercase t": {start("20250101t000000"), ""},
		"DTSTART sign":        {start("+0250101T000000"), "DTSTART"},
		"DTSTART spaces":      {start("2025 101T000000"), "DTSTART"},
		"RDATE fraction":      {std("RDATE:20250101T000000.5"), "RDATE"},
		"RDATE short":         {std("RDATE:20250101T00000"), "RDATE"},
		"UNTIL fraction":      {std("RRULE:FREQ=YEARLY;UNTIL=20250101T00000.5Z"), "UNTIL"},
		"UNTIL letters":       {std("RRULE:FREQ=YEARLY;UNTIL=2025010XT000000Z"), "UNTIL"},
	} {
		_, _, err := zoneTZif(t, c.text)
		if c.prop == "" {
			// A lower-case T is the same value (names and letters fold).
			if err != nil {
				t.Errorf("%s: %v", name, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), c.prop) || !strings.Contains(err.Error(), "YYYYMMDDTHHMMSS") {
			t.Errorf("%s: err %v, want one naming %s and the form", name, err, c.prop)
		}
	}
}

// The reference evaluator reads zero instants and TEXT escapes itself, so
// checkRef is an oracle for them too.
func TestVTimezoneReferenceZeroAndText(t *testing.T) {
	escaped := vtzText("Z", obsText("STANDARD", "00010101T000000", "+0000", "+0100", "RRULE:FREQ=YEARLY;COUNT=3", `TZNAME:A\,B\;C`))
	for _, text := range []string{
		escaped,
		vtzText("Z",
			obsText("STANDARD", "00000101T000000", "+0000", "+0100", "RRULE:FREQ=YEARLY;UNTIL=00010101T000000Z", "TZNAME:Z1"),
			obsText("DAYLIGHT", "00010701T000000", "+0100", "+0200", "RRULE:FREQ=YEARLY;COUNT=2", "TZNAME:Z2")),
		vtzText("Z",
			obsText("STANDARD", "00010101T000000", "+0000", "+0100", "RRULE:FREQ=YEARLY;UNTIL=00010101T000001Z"),
			obsText("DAYLIGHT", "00010601T000000", "+0100", "+0200")),
	} {
		checkRef(t, text)
	}
	ref := newRefZone(t, escaped)
	if got := ref.lookup(time.Date(2, 6, 1, 0, 0, 0, 0, time.UTC).Unix()); got != (zoneType{offset: 3600, name: "A,B;C"}) {
		t.Fatalf("reference reads %+v", got)
	}
	if n := len(ref.onsets); n != 3 || time.Unix(ref.onsets[0].at, 0).UTC() != time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC) {
		t.Fatalf("reference onsets %v", ref.onsets)
	}
	// A rule it cannot expand completely says so.
	if z := newRefZone(t, vtzText("Z", obsText("STANDARD", "00010101T000000", "+0000", "+0100", "RRULE:FREQ=YEARLY"))); z.unsupported == "" {
		t.Fatal("an open rule from a zero DTSTART was taken as expanded")
	}
}

// skipSlowCompile skips a single-goroutine test whose zones are compiled to
// year 9999 when -short is given. CI runs the full suite without -short and
// again with -race -short, so these run once, without the race detector,
// which multiplies their cost and finds nothing in one goroutine.
func skipSlowCompile(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("slow compile; runs without -short")
	}
}
