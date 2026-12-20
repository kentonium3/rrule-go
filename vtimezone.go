package rrule

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Limits on VTIMEZONE processing, which bound its time and memory. Exceeding
// any of them is an error that names the limit, never a truncation. They apply
// only to VTIMEZONE components: text without one meets none of them.
const (
	maxVTimezones  = 64        // VTIMEZONE components per parse
	maxZoneBytes   = 256 << 10 // bytes of one VTIMEZONE's unfolded lines
	maxZoneLine    = 8 << 10   // bytes of one unfolded line in a VTIMEZONE
	maxObservances = 1000      // STANDARD and DAYLIGHT components per VTIMEZONE
	maxZoneRdates  = 10000     // RDATE values per VTIMEZONE
	maxRuleList    = 64        // values in one list part of an observance RRULE
	maxTimeProduct = 24        // BYHOUR × BYMINUTE × BYSECOND list sizes
	maxZoneCost    = 40000     // static cost per VTIMEZONE (see ruleWeight)
	maxParseCost   = 4 * maxZoneCost
	maxRawOnsets   = 100000 // raw onsets per VTIMEZONE, before ties collapse
	maxParseOnsets = 4 * maxRawOnsets
	maxZoneTypes   = maxTZifTypes - 1 // zone types besides type 0
)

// zoneWorkLimit is the iterator work cap per VTIMEZONE, in the units the
// stop signal charges (see workCap); a parse may spend four times as much.
// It is the backstop behind the static cost, which rejects expensive rules
// before any iteration. The worst statically accepted VTIMEZONE charges about
// 29.3 million units (40,000 years of an ordinary yearly rule at about 732
// units a year), so the cap leaves room to spare. It is a variable only so
// tests can lower it.
var zoneWorkLimit = 48000000

// vtzIteratorCreated is a test hook: it is called each time the compiler
// creates a capped iterator, so tests can check that the static cost rejects
// a zone before any iteration.
var vtzIteratorCreated func()

// Static cost weights (ruleWeight), calibrated from measured scan times.
const (
	// setposScale is the BYSETPOS weight of a rule whose candidate days can
	// fill a whole year: ranking candidates costs about 0.045 µs per candidate
	// day and year, against about 0.9 µs per year for an ordinary rule.
	setposScale = 20
	// filterScale is the number of list comparisons per year that weighs as
	// one year of an ordinary rule.
	filterScale = 2048
)

// ParseVTimezone reads one VTIMEZONE component (RFC 5545 section 3.6.5) and
// returns a location named by its TZID. The text may be wrapped in a
// VCALENDAR, whose own properties (VERSION, PRODID, CALSCALE, METHOD and any
// others) are ignored; it must hold exactly one VTIMEZONE and no other
// component.
//
// The text is read as content lines, as rule text is: folded lines are
// unfolded, and lines may end in CRLF, LF or CR. The TZID is TEXT-decoded
// and kept exactly, case and any leading '/' included. Each observance's
// onsets are its RRULE's occurrences (including DTSTART only when the rule
// produces it) and its RDATEs, or without an RRULE its DTSTART and RDATEs,
// each read in its TZOFFSETFROM. Open rules run to the end of local year
// 9999. Before the earliest onset its TZOFFSETFROM applies, with a numeric
// name such as "+0130".
//
// Only zones within the supported profile are accepted: observance rules
// with FREQ=YEARLY, offset changes of at most 24 hours, and more than 72
// hours between changes. Compilation is bounded in time and memory; a
// VTIMEZONE over any limit is an error. Each call returns a new location,
// and ParseVTimezone is safe for concurrent use. Supply the location to
// rule text through Parser.Resolver.
//
// A TZID that holds a double quote or a control character other than a tab,
// such as a line break written as \n, is an error, as no TZID parameter can
// refer to it.
func ParseVTimezone(text string) (*time.Location, error) {
	lines := logicalLines(text)
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	props, zones, candidate, err := splitComponents(lines)
	if err != nil {
		return nil, fmt.Errorf("ParseVTimezone: %v", err)
	}
	switch candidate {
	case "":
		for _, p := range props {
			if strings.TrimSpace(p) != "" {
				if len(p) > 64 {
					p = p[:64] + "..."
				}
				return nil, fmt.Errorf("ParseVTimezone: property %q is outside every component; the text must hold one VTIMEZONE, optionally in a VCALENDAR", p)
			}
		}
	case "VCALENDAR":
		// Its own properties are ignored.
	default:
		return nil, fmt.Errorf("ParseVTimezone: a %s component is not allowed; the text must hold one VTIMEZONE and no other component", candidate)
	}
	// splitComponents skips components that cannot hold rule lines, and
	// allows them anywhere. Here only an optional outer VCALENDAR, a
	// VTIMEZONE at the top or directly in it, and STANDARD and DAYLIGHT
	// directly in the VTIMEZONE are allowed. BEGIN and END balance, as
	// splitComponents has checked.
	var stack []string
	calendars, timezones := 0, 0
	for i, line := range lines {
		if !isDelimiter(line) {
			continue
		}
		delim, name, err := delimiterName(line)
		if err != nil {
			return nil, fmt.Errorf("ParseVTimezone: line %d: %v", i+1, err)
		}
		if delim == "END" {
			stack = stack[:len(stack)-1]
			continue
		}
		parent := ""
		if len(stack) > 0 {
			parent = stack[len(stack)-1]
		}
		allowed := false
		switch name {
		case "VCALENDAR":
			allowed = parent == "" && calendars == 0 && timezones == 0
			calendars++
		case "VTIMEZONE":
			allowed = parent == "" && calendars == 0 || parent == "VCALENDAR"
			timezones++
		case "STANDARD", "DAYLIGHT":
			allowed = parent == "VTIMEZONE"
		}
		if !allowed {
			return nil, fmt.Errorf("ParseVTimezone: BEGIN:%s at line %d is not allowed here; the text must hold one VTIMEZONE, optionally in one VCALENDAR, and no other component", name, i+1)
		}
		stack = append(stack, name)
	}
	switch len(zones) {
	case 0:
		return nil, fmt.Errorf("ParseVTimezone: no VTIMEZONE component")
	case 1:
	default:
		return nil, fmt.Errorf("ParseVTimezone: VTIMEZONE components at lines %d and %d; the text must hold exactly one", zones[0].line, zones[1].line)
	}
	locs, err := compileZones(zones)
	if err != nil {
		return nil, err
	}
	for _, loc := range locs {
		if name := loc.String(); !writableTZID(name) {
			return nil, fmt.Errorf("ParseVTimezone: TZID %q at line %d contains a double quote or a control character, which a TZID parameter cannot hold", name, zones[0].line)
		}
		return loc, nil
	}
	return nil, fmt.Errorf("ParseVTimezone: no location") // not reached
}

// writableTZID reports whether a TZID parameter can hold name, quoted if
// need be: RFC 5545 section 3.1 allows neither a double quote nor a control
// character other than HTAB in a parameter value. String() could not write a
// rule in a location with any other name back as readable text.
func writableTZID(name string) bool {
	for i := 0; i < len(name); i++ {
		if c := name[i]; c < ' ' && c != '\t' || c == 0x7f || c == '"' {
			return false
		}
	}
	return true
}

// compileZones compiles each VTIMEZONE block of one parse, in source order,
// under one parse budget, and returns the locations keyed by exact TZID. It
// fails on the first error in source order. Two blocks with the same TZID
// are an error naming both BEGIN lines. More than maxVTimezones blocks are
// rejected before any is read.
//
// Each block's static cost is checked against the zone and parse limits
// before its observances are iterated, and its iterators share a work cap
// whose parent is the parse's. Every location is new: nothing is shared with
// another parse.
func compileZones(zones []vtzSource) (map[string]*time.Location, error) {
	if len(zones) > maxVTimezones {
		return nil, tooManyZones(zones[maxVTimezones].line)
	}
	b := newParseBudget()
	locs := make(map[string]*time.Location, len(zones))
	defined := make(map[string]int, len(zones))
	for _, src := range zones {
		def, err := readVTimezone(src)
		if err != nil {
			return nil, err
		}
		if prev, ok := defined[def.tzid]; ok {
			return nil, fmt.Errorf("VTIMEZONE %s: defined twice, by the VTIMEZONE components at lines %d and %d", def.tzid, prev, src.line)
		}
		defined[def.tzid] = src.line
		data, err := def.compile(b)
		if err != nil {
			return nil, err
		}
		loc, err := time.LoadLocationFromTZData(def.tzid, data)
		if err != nil {
			return nil, fmt.Errorf("VTIMEZONE %s: %v", def.tzid, err)
		}
		locs[def.tzid] = loc
	}
	return locs, nil
}

// parseBudget is shared by the VTIMEZONEs of one parse.
type parseBudget struct {
	work   workCap // iterator work; each zone's cap has it as parent
	cost   int     // static cost so far
	onsets int     // raw onsets so far
}

func newParseBudget() *parseBudget {
	return &parseBudget{work: workCap{limit: 4 * zoneWorkLimit}}
}

// compileTZif reads one VTIMEZONE block and compiles it to TZif data under b.
func compileTZif(src vtzSource, b *parseBudget) (tzid string, data []byte, err error) {
	def, err := readVTimezone(src)
	if err != nil {
		return "", nil, err
	}
	data, err = def.compile(b)
	return def.tzid, data, err
}

// vtzDefinition is one VTIMEZONE as read.
type vtzDefinition struct {
	tzid        string
	line        int // BEGIN:VTIMEZONE
	observances []observance
}

// observance is one STANDARD or DAYLIGHT component as read.
type observance struct {
	daylight  bool
	line      int // its BEGIN line
	startLine int // its DTSTART line
	start     civilFields
	from, to  int      // offsets in seconds
	rule      *ROption // nil without an RRULE
	hasUntil  bool
	until     int64 // UNTIL in Unix seconds, when hasUntil
	rdates    []civilFields
	name      string // first TZNAME, else the numeric form of to
}

// tuple is what an onset of o puts in force.
func (o *observance) tuple() zoneTuple {
	return zoneTuple{offset: o.to, dst: o.daylight, name: o.name}
}

func (o *observance) kind() string {
	if o.daylight {
		return "DAYLIGHT"
	}
	return "STANDARD"
}

// zoneTuple is an offset, DST flag and name in force.
type zoneTuple struct {
	offset int
	dst    bool
	name   string
}

// rawOnset is one onset before the timeline is built: its UTC instant in
// Unix seconds and the index of its observance.
type rawOnset struct {
	at  int64
	obs int
}

// delimiterName returns a BEGIN or END line's delimiter and its upper-cased
// component name.
func delimiterName(line string) (delim, name string, err error) {
	delim, rest, err := splitContentLine(line)
	if err != nil {
		return "", "", err
	}
	value, hasColon, err := propertyValue(rest)
	if err != nil {
		return "", "", err
	}
	name = asciiUpper(strings.TrimSpace(value))
	if !hasColon || name == "" {
		return "", "", fmt.Errorf("%s has no component name", delim)
	}
	return delim, name, nil
}

// readVTimezone reads and validates one VTIMEZONE block. Sizes are checked
// before any line is split: each line against maxZoneLine and the whole block
// against maxZoneBytes, counting the bytes of its unfolded lines without line
// ends. A first pass finds the TZID in the VTIMEZONE's own lines; errors
// before it is known start "VTIMEZONE (line N):", with N the BEGIN line, and
// later ones "VTIMEZONE <tzid>:". Observances are counted as they are read,
// and RDATE values before each is parsed.
func readVTimezone(src vtzSource) (*vtzDefinition, error) {
	early := func(format string, args ...interface{}) error {
		return fmt.Errorf("VTIMEZONE (line %d): %s", src.line, fmt.Sprintf(format, args...))
	}
	total := 0
	for i, line := range src.lines {
		if len(line) > maxZoneLine {
			return nil, early("line %d is %d bytes, over the limit of %d bytes per line", src.line+i, len(line), maxZoneLine)
		}
		total += len(line)
	}
	if total > maxZoneBytes {
		return nil, early("%d bytes, over the limit of %d bytes per VTIMEZONE", total, maxZoneBytes)
	}
	n := len(src.lines)
	if n < 2 {
		return nil, early("not a VTIMEZONE block")
	}
	if d, name, err := delimiterName(src.lines[0]); err != nil || d != "BEGIN" || name != "VTIMEZONE" {
		return nil, early("not a VTIMEZONE block")
	}
	if d, name, err := delimiterName(src.lines[n-1]); err != nil || d != "END" || name != "VTIMEZONE" {
		return nil, early("not a VTIMEZONE block")
	}

	// Pass 1: the structure and the TZID.
	tzid, tzidLine, depth, open := "", 0, 0, ""
	for i := 1; i < n-1; i++ {
		line, lineNo := src.lines[i], src.line+i
		if isDelimiter(line) {
			delim, name, err := delimiterName(line)
			switch {
			case err != nil:
				return nil, early("line %d: %v", lineNo, err)
			case delim == "BEGIN" && (depth != 0 || name != "STANDARD" && name != "DAYLIGHT"):
				return nil, early("BEGIN:%s at line %d is not allowed here; a VTIMEZONE holds STANDARD and DAYLIGHT components", name, lineNo)
			case delim == "BEGIN":
				depth, open = 1, name
			case depth != 1 || name != open:
				return nil, early("END:%s at line %d does not match", name, lineNo)
			default:
				depth = 0
			}
			continue
		}
		if depth != 0 || strings.TrimSpace(line) == "" {
			continue
		}
		name, rest, err := splitContentLine(line)
		if err != nil {
			return nil, early("line %d: %v", lineNo, err)
		}
		if name != "TZID" {
			continue
		}
		if tzidLine != 0 {
			return nil, early("TZID appears twice, at lines %d and %d", tzidLine, lineNo)
		}
		value, hasColon, err := propertyValue(rest)
		if err != nil || !hasColon {
			return nil, early("TZID at line %d has no value", lineNo)
		}
		tzid, tzidLine = decodeText(value), lineNo
		if tzid == "" {
			return nil, early("TZID at line %d is empty", lineNo)
		}
	}
	if depth != 0 {
		return nil, early("BEGIN:%s has no END", open)
	}
	if tzidLine == 0 {
		return nil, early("no TZID property")
	}

	// Pass 2: the observances.
	def := &vtzDefinition{tzid: tzid, line: src.line}
	fail := func(format string, args ...interface{}) error {
		return fmt.Errorf("VTIMEZONE %s: %s", tzid, fmt.Sprintf(format, args...))
	}
	rdates := 0
	var cur *observanceReader
	for i := 1; i < n-1; i++ {
		line, lineNo := src.lines[i], src.line+i
		if isDelimiter(line) {
			delim, name, _ := delimiterName(line) // checked in pass 1
			if delim == "BEGIN" {
				if len(def.observances) == maxObservances {
					return nil, fail("more than %d observances at line %d (limit: observances per VTIMEZONE)", maxObservances, lineNo)
				}
				cur = &observanceReader{o: observance{daylight: name == "DAYLIGHT", line: lineNo}}
				continue
			}
			if err := cur.finish(); err != nil {
				return nil, fail("%s at line %d: %v", cur.o.kind(), cur.o.line, err)
			}
			def.observances = append(def.observances, cur.o)
			cur = nil
			continue
		}
		if cur == nil || strings.TrimSpace(line) == "" {
			continue
		}
		name, rest, err := splitContentLine(line)
		if err != nil {
			return nil, fail("line %d: %v", lineNo, err)
		}
		if err := cur.property(name, rest, lineNo, &rdates); err != nil {
			return nil, fail("%s at line %d: %v", cur.o.kind(), cur.o.line, err)
		}
	}
	if len(def.observances) == 0 {
		return nil, fail("no STANDARD or DAYLIGHT observance")
	}
	return def, nil
}

// observanceReader collects one observance's properties.
type observanceReader struct {
	o                                  observance
	fromLine, toLine, ruleLine, nameAt int
}

// property reads one property line of the observance. Unknown properties,
// COMMENT and X- names included, are ignored. rdates counts the VTIMEZONE's
// RDATE values.
func (r *observanceReader) property(name, rest string, lineNo int, rdates *int) error {
	switch name {
	case "DTSTART":
		if r.o.startLine != 0 {
			return fmt.Errorf("DTSTART appears twice, at lines %d and %d", r.o.startLine, lineNo)
		}
		value, err := localValue(name, rest, lineNo)
		if err != nil {
			return err
		}
		if r.o.start, err = localDateTime(name, value, lineNo); err != nil {
			return err
		}
		r.o.startLine = lineNo
	case "RDATE":
		value, err := localValue(name, rest, lineNo)
		if err != nil {
			return err
		}
		for {
			item, more := value, false
			if i := strings.IndexByte(value, ','); i >= 0 {
				item, value, more = value[:i], value[i+1:], true
			}
			if *rdates++; *rdates > maxZoneRdates {
				return fmt.Errorf("RDATE at line %d: more than %d RDATE values (limit: RDATE values per VTIMEZONE)", lineNo, maxZoneRdates)
			}
			t, err := localDateTime(name, item, lineNo)
			if err != nil {
				return err
			}
			r.o.rdates = append(r.o.rdates, t)
			if !more {
				break
			}
		}
	case "TZOFFSETFROM", "TZOFFSETTO":
		at, dst := &r.fromLine, &r.o.from
		if name == "TZOFFSETTO" {
			at, dst = &r.toLine, &r.o.to
		}
		if *at != 0 {
			return fmt.Errorf("%s appears twice, at lines %d and %d", name, *at, lineNo)
		}
		value, hasColon, err := propertyValue(rest)
		if err == nil && !hasColon {
			err = fmt.Errorf("no value")
		}
		if err == nil {
			*dst, err = parseUTCOffset(value)
		}
		if err != nil {
			return fmt.Errorf("%s at line %d: %v", name, lineNo, err)
		}
		*at = lineNo
	case "RRULE":
		if r.ruleLine != 0 {
			return fmt.Errorf("RRULE appears twice, at lines %d and %d", r.ruleLine, lineNo)
		}
		value, hasColon, err := propertyValue(rest)
		if err == nil && !hasColon {
			err = fmt.Errorf("no value")
		}
		if err == nil {
			r.o.rule, r.o.hasUntil, err = parseObservanceRule(value)
		}
		if err != nil {
			return fmt.Errorf("RRULE at line %d: %v", lineNo, err)
		}
		if r.o.hasUntil {
			r.o.until = r.o.rule.Until.Unix()
		}
		r.ruleLine = lineNo
	case "TZNAME":
		if r.nameAt != 0 {
			return nil // the first TZNAME wins
		}
		value, hasColon, err := propertyValue(rest)
		if err == nil && !hasColon {
			err = fmt.Errorf("no value")
		}
		if err != nil {
			return fmt.Errorf("TZNAME at line %d: %v", lineNo, err)
		}
		value = decodeText(value)
		for i := 0; i < len(value); i++ {
			if value[i] < ' ' || value[i] == 0x7f {
				return fmt.Errorf("TZNAME at line %d contains a control character, which a zone abbreviation cannot hold", lineNo)
			}
		}
		r.o.name, r.nameAt = value, lineNo
	}
	return nil
}

// finish checks the required properties. An observance without a TZNAME (or
// with an empty one) is named by the numeric form of its TZOFFSETTO.
func (r *observanceReader) finish() error {
	switch {
	case r.o.startLine == 0:
		return fmt.Errorf("no DTSTART")
	case r.fromLine == 0:
		return fmt.Errorf("no TZOFFSETFROM")
	case r.toLine == 0:
		return fmt.Errorf("no TZOFFSETTO")
	}
	if r.o.name == "" {
		r.o.name = numericOffset(r.o.to)
	}
	return nil
}

// localValue returns the value of an observance DTSTART or RDATE line after
// checking its parameters. Observance times are local DATE-TIME values (RFC
// 5545 section 3.6.5): a TZID parameter, or a VALUE other than DATE-TIME, is
// an error. Other parameters are ignored.
func localValue(prop, rest string, lineNo int) (string, error) {
	if rest[0] == ':' {
		return rest[1:], nil
	}
	params, value, ok, err := splitParamsValue(rest[1:])
	if err == nil && !ok {
		err = fmt.Errorf("no value")
	}
	if err != nil {
		return "", fmt.Errorf("%s at line %d: %v", prop, lineNo, err)
	}
	for _, param := range splitParams(params) {
		name, v, ok := paramParts(param)
		switch {
		case !ok:
			return "", fmt.Errorf("%s at line %d: bad parameter %q", prop, lineNo, param)
		case name == "TZID":
			return "", fmt.Errorf("%s at line %d: TZID is not allowed; an observance's times are local", prop, lineNo)
		case name == "VALUE" && asciiUpper(v) != "DATE-TIME":
			return "", fmt.Errorf("%s at line %d: VALUE=%s is not allowed; an observance's times are local DATE-TIME values", prop, lineNo, v)
		}
	}
	return value, nil
}

// localDateTime reads a local DATE-TIME value (no Z, no DATE, no PERIOD).
func localDateTime(prop, value string, lineNo int) (civilFields, error) {
	u := asciiUpper(value)
	switch {
	case strings.IndexByte(u, '/') >= 0:
		return civilFields{}, fmt.Errorf("%s at line %d: %s is a PERIOD; an observance's times are local DATE-TIME values", prop, lineNo, value)
	case strings.HasSuffix(u, "Z"):
		return civilFields{}, fmt.Errorf("%s at line %d: %s is UTC; an observance's times are local", prop, lineNo, value)
	case len(u) == len(DateFormat):
		return civilFields{}, fmt.Errorf("%s at line %d: %s is a DATE; an observance's times are local DATE-TIME values", prop, lineNo, value)
	}
	if !isDateTimeForm(u) {
		return civilFields{}, fmt.Errorf("%s at line %d: %s is not a local DATE-TIME of the form YYYYMMDDTHHMMSS", prop, lineNo, value)
	}
	t, err := time.Parse(LocalDateTimeFormat, u)
	if err != nil {
		return civilFields{}, fmt.Errorf("%s at line %d: %v", prop, lineNo, err)
	}
	return civilFromTime(t), nil
}

// isDateTimeForm reports whether u is exactly YYYYMMDDTHHMMSS: eight digits,
// T and six digits. time.Parse alone would also take fractional seconds.
func isDateTimeForm(u string) bool {
	return len(u) == len(LocalDateTimeFormat) && u[8] == 'T' && allDigits(u[:8]) && allDigits(u[9:])
}

// parseUTCOffset reads a UTC-OFFSET value (RFC 5545 section 3.3.14):
// [+-]HHMM or [+-]HHMMSS, hours 00 to 23, minutes and seconds 00 to 59, and no
// negative zero.
func parseUTCOffset(v string) (int, error) {
	if len(v) != 5 && len(v) != 7 || v[0] != '+' && v[0] != '-' {
		return 0, fmt.Errorf("%q is not a UTC offset of the form +HHMM or +HHMMSS", v)
	}
	if !allDigits(v[1:]) {
		return 0, fmt.Errorf("%q is not a UTC offset of the form +HHMM or +HHMMSS", v)
	}
	h, _ := strconv.Atoi(v[1:3])
	m, _ := strconv.Atoi(v[3:5])
	s := 0
	if len(v) == 7 {
		s, _ = strconv.Atoi(v[5:7])
	}
	if h > 23 || m > 59 || s > 59 {
		return 0, fmt.Errorf("%q is out of range: hours 00 to 23, minutes and seconds 00 to 59", v)
	}
	off := h*3600 + m*60 + s
	if v[0] == '-' {
		if off == 0 {
			return 0, fmt.Errorf("%q is not allowed: a zero offset is written with +", v)
		}
		off = -off
	}
	return off, nil
}

// numericOffset is the numeric name of an offset: +HHMM, or +HHMMSS when it
// has seconds.
func numericOffset(off int) string {
	sign := byte('+')
	if off < 0 {
		sign, off = '-', -off
	}
	b := []byte{sign, byte('0' + off/36000), byte('0' + off/3600%10), byte('0' + off/600%6), byte('0' + off/60%10)}
	if s := off % 60; s != 0 {
		b = append(b, byte('0'+s/10), byte('0'+s%10))
	}
	return string(b)
}

// decodeText decodes an RFC 5545 TEXT value (section 3.3.11): \\, \; and \,
// are the escaped characters and \n or \N a line break. Any other backslash
// is kept as written.
func decodeText(s string) string {
	if strings.IndexByte(s, '\\') < 0 {
		return s
	}
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '\\' && i+1 < len(s) {
			switch s[i+1] {
			case '\\', ';', ',':
				c = s[i+1]
				i++
			case 'n', 'N':
				c = '\n'
				i++
			}
		}
		b = append(b, c)
	}
	return string(b)
}

// parseObservanceRule reads an observance RRULE value. Each part's name is
// checked against the RFC 5545 rule parts before anything is parsed, so the
// library's extensions (an inline DTSTART, BYEASTER) are errors and the
// observance's DTSTART stays authoritative. FREQ must be YEARLY, UNTIL a UTC
// DATE-TIME, each list part at most maxRuleList values and the BYHOUR ×
// BYMINUTE × BYSECOND list sizes at most maxTimeProduct. The value is then
// parsed by the rule-part parser in default (strict) mode. That parse has no
// DTSTART, so the check that an event rule's UNTIL matches its DTSTART's form
// does not apply: an observance's floating DTSTART takes a UTC UNTIL.
func parseObservanceRule(value string) (opt *ROption, hasUntil bool, err error) {
	product := 1
	for rest := value; ; {
		part, more := rest, false
		if i := strings.IndexByte(rest, ';'); i >= 0 {
			part, rest, more = rest[:i], rest[i+1:], true
		}
		eq := strings.IndexByte(part, '=')
		if eq < 0 {
			return nil, false, fmt.Errorf("rule part %q has no value", part)
		}
		name, v := asciiUpper(part[:eq]), part[eq+1:]
		switch name {
		case "FREQ":
			if asciiUpper(v) != "YEARLY" {
				return nil, false, fmt.Errorf("FREQ=%s is not allowed; an observance rule must be FREQ=YEARLY", v)
			}
		case "UNTIL":
			if u := asciiUpper(v); len(u) != len(DateTimeFormat) || u[len(u)-1] != 'Z' || !isDateTimeForm(u[:len(u)-1]) {
				return nil, false, fmt.Errorf("UNTIL=%s must be a UTC date-time of the form YYYYMMDDTHHMMSSZ (RFC 5545 section 3.3.10)", v)
			}
			hasUntil = true
		case "INTERVAL", "COUNT", "WKST":
		case "BYSECOND", "BYMINUTE", "BYHOUR", "BYDAY", "BYMONTHDAY", "BYYEARDAY", "BYWEEKNO", "BYMONTH", "BYSETPOS":
			n := strings.Count(v, ",") + 1
			if n > maxRuleList {
				return nil, false, fmt.Errorf("%s has %d values, over the limit of %d values per rule part", name, n, maxRuleList)
			}
			if name == "BYSECOND" || name == "BYMINUTE" || name == "BYHOUR" {
				product *= n
			}
		default:
			return nil, false, fmt.Errorf("rule part %s is not allowed in an observance; only the RFC 5545 rule parts are", part[:eq])
		}
		if !more {
			break
		}
	}
	if product > maxTimeProduct {
		return nil, false, fmt.Errorf("BYHOUR × BYMINUTE × BYSECOND gives %d times, over the limit of %d", product, maxTimeProduct)
	}
	opt, err = strToROption("RRULE:"+value, time.UTC, nil, parseConfig{})
	if err != nil {
		return nil, false, err
	}
	return opt, hasUntil, nil
}

// maxMonthDays is the most days each month can have.
var maxMonthDays = [13]int{0, 31, 29, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}

// ruleWeight is the static cost of one year of a yearly observance rule, in
// units of one year of an ordinary rule, calibrated in the VTIMEZONE compile
// benchmarks:
//
//	weight = 1
//	       + 1 with BYWEEKNO
//	       + (D1 × |BYMONTHDAY| + 2 × D2 × |BYYEARDAY|) / filterScale
//	       + ceil(setposScale × D3 / 366), at least 1, with BYSETPOS
//
// D1, D2 and D3 are upper bounds on the days per year that reach the
// BYMONTHDAY filter, the BYYEARDAY filter and BYSETPOS ranking. D1 is the
// smallest of 366, the days of the BYMONTH months, 10 per BYWEEKNO value, and
// for BYDAY 5 days per plain weekday and month and one per numbered weekday
// and month (53 and one per year without BYMONTH); D2 adds |BYMONTHDAY| per
// month, and D3 |BYYEARDAY|. List sizes count distinct values. Each filter
// compares a day with every value of its list, and ranking costs about one
// twentieth of a year's scan per candidate day.
func ruleWeight(o *ROption) int {
	least := func(a, b int) int {
		if b < a {
			return b
		}
		return a
	}
	months, days := 12, 366
	if len(o.Bymonth) > 0 {
		var seen [13]bool
		months, days = 0, 0
		for _, m := range o.Bymonth {
			if m >= 1 && m <= 12 && !seen[m] {
				seen[m] = true
				months++
				days += maxMonthDays[m]
			}
		}
	}
	w := 1
	d1 := days
	if len(o.Byweekno) > 0 {
		w++
		d1 = least(d1, 10*len(distinctInts(o.Byweekno)))
	}
	if len(o.Byweekday) > 0 {
		var plain [7]bool
		nPlain := 0
		for _, wd := range o.Byweekday {
			if wd.n == 0 && !plain[wd.weekday] {
				plain[wd.weekday] = true
				nPlain++
			}
		}
		nOrdinal := len(distinctWeekdays(o.Byweekday)) - nPlain
		per := 53*nPlain + nOrdinal
		if len(o.Bymonth) > 0 {
			per = months * (5*nPlain + nOrdinal)
		}
		d1 = least(d1, per)
	}
	md, yd := len(distinctInts(o.Bymonthday)), len(distinctInts(o.Byyearday))
	d2 := d1
	if md > 0 {
		d2 = least(d2, md*months)
	}
	d3 := d2
	if yd > 0 {
		d3 = least(d3, yd)
	}
	w += (d1*md + 2*d2*yd) / filterScale
	if len(o.Bysetpos) > 0 {
		s := (setposScale*d3 + 365) / 366
		if s < 1 {
			s = 1
		}
		w += s
	}
	return w
}

// footprint is the memory a rule takes whatever its span, in static cost
// units of 512 bytes: parsing it and building its rule and iterator. Each
// list value takes at most about 250 bytes, and BYSETPOS adds per-day
// segments for a whole year, about 74 KB. Measured, a plain rule takes
// 9.5 KB, one with 64 ordinal BYDAY values 26 KB, and one with every list
// part at its limit 124 KB; the estimate is above each. Charged against
// maxZoneCost and maxParseCost, it holds the iterators' fixed memory to
// about 20 MB per VTIMEZONE and 80 MB per parse.
func footprint(o *ROption) int {
	values := len(o.Bysetpos) + len(o.Bymonth) + len(o.Bymonthday) + len(o.Byyearday) +
		len(o.Byweekno) + len(o.Byweekday) + len(o.Byhour) + len(o.Byminute) + len(o.Bysecond)
	f := 24 + (values+1)/2
	if len(o.Bysetpos) > 0 {
		f += 160
	}
	return f
}

// cost is the observance's static cost: the years its rule may scan times
// ruleWeight, and at least the rule's footprint. The span runs from
// DTSTART's year to the earlier of UNTIL's year and 9999; COUNT never
// shortens it, since it bounds the occurrences produced, not the years
// scanned. An observance without an RRULE costs nothing: its memory is
// bounded by the text limits.
func (o *observance) cost() int {
	if o.rule == nil {
		return 0
	}
	end := MAXYEAR
	if o.hasUntil {
		if y := time.Unix(o.until, 0).UTC().Year(); y < end {
			end = y
		}
	}
	span := end - o.start.year + 1
	if span < 1 {
		span = 1
	}
	c := span * ruleWeight(o.rule)
	if f := footprint(o.rule); f > c {
		c = f
	}
	return c
}

// compile turns the definition into TZif data under b: the static cost
// first, then onset expansion, the timeline and encoding.
func (d *vtzDefinition) compile(b *parseBudget) ([]byte, error) {
	cost := 0
	for i := range d.observances {
		cost += d.observances[i].cost()
	}
	if cost > maxZoneCost {
		return nil, d.errorf("static cost %d, over the limit of %d per VTIMEZONE (years scanned × rule weight, at least the rule's footprint)", cost, maxZoneCost)
	}
	if b.cost+cost > maxParseCost {
		return nil, d.errorf("static cost %d brings the parse to %d, over the limit of %d per parse (years scanned × rule weight, at least the rule's footprint)",
			cost, b.cost+cost, maxParseCost)
	}
	b.cost += cost
	raw, err := d.expand(b, &workCap{limit: zoneWorkLimit, parent: &b.work})
	if err != nil {
		return nil, err
	}
	types, trans, err := d.timeline(raw)
	if err != nil {
		return nil, err
	}
	data, err := encodeTZif(types, trans)
	if err != nil {
		return nil, d.errorf("%v", err)
	}
	return data, nil
}

func (d *vtzDefinition) errorf(format string, args ...interface{}) error {
	return fmt.Errorf("VTIMEZONE %s: %s", d.tzid, fmt.Sprintf(format, args...))
}

// expand collects every observance's raw onsets. A rule runs in a fixed zone
// at the observance's TZOFFSETFROM, with UNTIL and COUNT as written, or
// without UNTIL to the end of local year 9999; it iterates with a capped
// iterator charging c, which is flushed after each observance. RDATEs are
// onsets whatever UNTIL and COUNT say. Without an RRULE, DTSTART and the
// RDATEs are the onsets. A stop by the work cap, or more raw onsets than the
// zone or parse allows, is an error.
//
// Go's zero time is NewRRule's sentinel for "now" (DTSTART) and "none"
// (UNTIL). When either instant would be zero, the rule runs in a zone δ = ±1
// second away from TZOFFSETFROM, which keeps every local field and moves
// every instant by −δ, so the evaluation UNTIL is UNTIL − δ; δ is +1 unless
// that makes either instant zero. Each occurrence's instant is then moved
// back by δ.
func (d *vtzDefinition) expand(b *parseBudget, c *workCap) ([]rawOnset, error) {
	var raw []rawOnset
	add := func(at int64, i int) error {
		if len(raw) >= maxRawOnsets {
			return d.errorf("more than %d raw onsets (limit: raw onsets per VTIMEZONE)", maxRawOnsets)
		}
		if b.onsets >= maxParseOnsets {
			return d.errorf("more than %d raw onsets in one parse (limit: raw onsets per parse)", maxParseOnsets)
		}
		b.onsets++
		raw = append(raw, rawOnset{at: at, obs: i})
		return nil
	}
	zero := time.Time{}.Unix()
	for i := range d.observances {
		o := &d.observances[i]
		start := o.start.utc().Unix() - int64(o.from)
		if o.rule == nil {
			if err := add(start, i); err != nil {
				return nil, err
			}
		} else {
			delta := int64(0)
			if start == zero || o.hasUntil && o.until == zero {
				delta = 1
				if start-1 == zero || o.hasUntil && o.until-1 == zero {
					delta = -1
				}
			}
			zone := time.FixedZone("", o.from+int(delta))
			opt := *o.rule
			opt.Dtstart = time.Date(o.start.year, o.start.month, o.start.day, o.start.hour, o.start.minute, o.start.second, 0, zone)
			if o.hasUntil {
				opt.Until = time.Unix(o.until-delta, 0).UTC()
			} else {
				opt.Until = time.Date(MAXYEAR, 12, 31, 23, 59, 59, 0, zone)
			}
			r, err := NewRRule(opt)
			if err != nil {
				return nil, d.errorf("%s at line %d: RRULE: %v", o.kind(), o.line, err)
			}
			if vtzIteratorCreated != nil {
				vtzIteratorCreated()
			}
			next, sig := r.cappedIterator(c)
			for t, ok := next(); ok; t, ok = next() {
				if err := add(t.Unix()+delta, i); err != nil {
					return nil, err
				}
			}
			if sig.flush() {
				if c.limit > 0 && c.used > c.limit {
					return nil, d.errorf("%s at line %d: over the iterator work limit of %d units per VTIMEZONE", o.kind(), o.line, c.limit)
				}
				return nil, d.errorf("%s at line %d: over the iterator work limit of %d units per parse", o.kind(), o.line, b.work.limit)
			}
		}
		for _, rd := range o.rdates {
			if err := add(rd.utc().Unix()-int64(o.from), i); err != nil {
				return nil, err
			}
		}
	}
	return raw, nil
}

// typeZero is the zone type before the earliest onsets, group: their
// TZOFFSETFROM, which must agree, the DST flag of the opposite observance kind
// (true when a STANDARD onset is among them, since the time before it was
// daylight time), and a numeric name.
func typeZero(obs []observance, group []rawOnset) (zoneTuple, error) {
	first := &obs[group[0].obs]
	standard := false
	for _, g := range group {
		o := &obs[g.obs]
		if o.from != first.from {
			return zoneTuple{}, fmt.Errorf("the earliest onsets, at %s, have different TZOFFSETFROM (DTSTART at lines %d and %d)",
				utcString(g.at), first.startLine, o.startLine)
		}
		if !o.daylight {
			standard = true
		}
	}
	return zoneTuple{offset: first.from, dst: standard, name: numericOffset(first.from)}, nil
}

func utcString(at int64) string {
	return time.Unix(at, 0).UTC().Format("2006-01-02T15:04:05Z")
}

// timeline builds the zone's types and transitions from its raw onsets. The
// onsets are sorted globally by instant; onsets at one instant must agree on
// their tuple, and count once. Type 0 is the time before the earliest onsets
// (typeZero). A transition that puts in force the tuple already in force,
// starting from type 0's, is pruned. The rest must fit the zone profile: each
// change, type 0 to the first included, at most 24 hours, and consecutive
// transitions more than 72 hours apart. Equal tuples share a type, except type
// 0, which no transition uses.
func (d *vtzDefinition) timeline(raw []rawOnset) ([]zoneType, []transition, error) {
	if len(raw) == 0 {
		return nil, nil, d.errorf("no onset: no observance yields an onset, so the zone defines no offset")
	}
	sort.Slice(raw, func(i, j int) bool {
		if raw[i].at != raw[j].at {
			return raw[i].at < raw[j].at
		}
		return raw[i].obs < raw[j].obs
	})
	end := 1
	for end < len(raw) && raw[end].at == raw[0].at {
		end++
	}
	cur, err := typeZero(d.observances, raw[:end])
	if err != nil {
		return nil, nil, d.errorf("%v", err)
	}
	types := []zoneType{{offset: cur.offset, isDST: cur.dst, name: cur.name}}
	index := make(map[zoneTuple]int)
	var trans []transition
	for i := 0; i < len(raw); {
		at, first := raw[i].at, &d.observances[raw[i].obs]
		tu := first.tuple()
		for i++; i < len(raw) && raw[i].at == at; i++ {
			if other := &d.observances[raw[i].obs]; other.tuple() != tu {
				return nil, nil, d.errorf("the observances with DTSTART at lines %d and %d give different offsets or names at %s",
					first.startLine, other.startLine, utcString(at))
			}
		}
		if tu == cur {
			continue
		}
		if jump := tu.offset - cur.offset; jump > 86400 || jump < -86400 {
			return nil, nil, d.errorf("the change at %s, from %s to %s, is more than 24 hours", utcString(at),
				numericOffset(cur.offset), numericOffset(tu.offset))
		}
		if n := len(trans); n > 0 && at-trans[n-1].at <= 72*3600 {
			return nil, nil, d.errorf("the changes at %s and %s are 72 hours or less apart; changes must be more than 72 hours apart",
				utcString(trans[n-1].at), utcString(at))
		}
		idx, ok := index[tu]
		if !ok {
			idx = len(types)
			if idx > maxZoneTypes {
				return nil, nil, d.errorf("more than %d zone types besides the time before the first onset (limit: zone types per VTIMEZONE)", maxZoneTypes)
			}
			index[tu] = idx
			types = append(types, zoneType{offset: tu.offset, isDST: tu.dst, name: tu.name})
		}
		trans = append(trans, transition{at: at, typ: idx})
		cur = tu
	}
	return types, trans, nil
}

// tooManyZones is the error for a VTIMEZONE beyond maxVTimezones, whose BEGIN
// is at the given line.
func tooManyZones(line int) error {
	return fmt.Errorf("VTIMEZONE (line %d): more than %d VTIMEZONE components in one text (limit: VTIMEZONE components per parse)",
		line, maxVTimezones)
}
