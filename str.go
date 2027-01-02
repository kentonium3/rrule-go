// 2017-2022, Teambition. All rights reserved.

package rrule

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const (
	// DateTimeFormat is date-time format used in iCalendar (RFC 5545)
	DateTimeFormat = "20060102T150405Z"
	// LocalDateTimeFormat is a date-time format without Z prefix
	LocalDateTimeFormat = "20060102T150405"
	// DateFormat is date format used in iCalendar (RFC 5545)
	DateFormat = "20060102"
)

func timeToStr(time time.Time) string {
	return time.UTC().Format(DateTimeFormat)
}

func strToTimeInLoc(str string, loc *time.Location) (time.Time, error) {
	if len(str) == len(DateFormat) {
		return time.ParseInLocation(DateFormat, str, loc)
	}
	if len(str) == len(LocalDateTimeFormat) {
		return time.ParseInLocation(LocalDateTimeFormat, str, loc)
	}
	// date-time format carries zone info
	return time.Parse(DateTimeFormat, str)
}

func (f Frequency) String() string {
	if f < YEARLY || f > SECONDLY {
		return "Frequency(" + strconv.Itoa(int(f)) + ")"
	}
	return [...]string{
		"YEARLY", "MONTHLY", "WEEKLY", "DAILY",
		"HOURLY", "MINUTELY", "SECONDLY"}[f]
}

func StrToFreq(str string) (Frequency, error) {
	freqMap := map[string]Frequency{
		"YEARLY": YEARLY, "MONTHLY": MONTHLY, "WEEKLY": WEEKLY, "DAILY": DAILY,
		"HOURLY": HOURLY, "MINUTELY": MINUTELY, "SECONDLY": SECONDLY,
	}
	result, ok := freqMap[str]
	if !ok {
		return 0, errors.New("undefined frequency: " + str)
	}
	return result, nil
}

func (wday Weekday) String() string {
	s := [...]string{"MO", "TU", "WE", "TH", "FR", "SA", "SU"}[wday.weekday]
	if wday.n == 0 {
		return s
	}
	return fmt.Sprintf("%+d%s", wday.n, s)
}

func strToWeekday(str string) (Weekday, error) {
	if len(str) < 2 {
		return Weekday{}, errors.New("undefined weekday: " + str)
	}
	weekMap := map[string]Weekday{
		"MO": MO, "TU": TU, "WE": WE, "TH": TH,
		"FR": FR, "SA": SA, "SU": SU}
	result, ok := weekMap[str[len(str)-2:]]
	if !ok {
		return Weekday{}, errors.New("undefined weekday: " + str)
	}
	if len(str) > 2 {
		n, e := strconv.Atoi(str[:len(str)-2])
		if e != nil {
			return Weekday{}, e
		}
		result.n = n
	}
	return result, nil
}

func strToWeekdays(value string) ([]Weekday, error) {
	contents := strings.Split(value, ",")
	result := make([]Weekday, len(contents))
	var e error
	for i, s := range contents {
		result[i], e = strToWeekday(s)
		if e != nil {
			return nil, e
		}
	}
	return result, nil
}

func appendIntsOption(options []string, key string, value []int) []string {
	if len(value) == 0 {
		return options
	}
	valueStr := make([]string, len(value))
	for i, v := range value {
		valueStr[i] = strconv.Itoa(v)
	}
	return append(options, fmt.Sprintf("%s=%s", key, strings.Join(valueStr, ",")))
}

func strToInts(value string) ([]int, error) {
	contents := strings.Split(value, ",")
	result := make([]int, len(contents))
	var e error
	for i, s := range contents {
		result[i], e = strconv.Atoi(s)
		if e != nil {
			return nil, e
		}
	}
	return result, nil
}

// String returns RRULE string with DTSTART if exists. e.g.
//
//	DTSTART;TZID=America/New_York:19970105T083000
//	RRULE:FREQ=YEARLY;INTERVAL=2;BYMONTH=1;BYDAY=SU;BYHOUR=8,9;BYMINUTE=30
func (option *ROption) String() string {
	str := option.RRuleString()
	if option.Dtstart.IsZero() {
		return str
	}

	return fmt.Sprintf("DTSTART%s\nRRULE:%s", parsedStartString(option.Dtstart, option.parsedStart()), str)
}

// RRuleString returns RRULE string exclude DTSTART
func (option *ROption) RRuleString() string {
	result := []string{fmt.Sprintf("FREQ=%v", option.Freq)}
	if option.Interval != 0 {
		result = append(result, fmt.Sprintf("INTERVAL=%v", option.Interval))
	}
	if option.Wkst != MO {
		result = append(result, fmt.Sprintf("WKST=%v", option.Wkst))
	}
	if option.Count != 0 {
		result = append(result, fmt.Sprintf("COUNT=%v", option.Count))
	}
	if !option.Until.IsZero() {
		result = append(result, fmt.Sprintf("UNTIL=%v", parsedUntilString(option.Until, option.parsedUntil())))
	}
	result = appendIntsOption(result, "BYSETPOS", option.Bysetpos)
	result = appendIntsOption(result, "BYMONTH", option.Bymonth)
	result = appendIntsOption(result, "BYMONTHDAY", option.Bymonthday)
	result = appendIntsOption(result, "BYYEARDAY", option.Byyearday)
	result = appendIntsOption(result, "BYWEEKNO", option.Byweekno)
	if len(option.Byweekday) != 0 {
		valueStr := make([]string, len(option.Byweekday))
		for i, wday := range option.Byweekday {
			valueStr[i] = wday.String()
		}
		result = append(result, fmt.Sprintf("BYDAY=%s", strings.Join(valueStr, ",")))
	}
	result = appendIntsOption(result, "BYHOUR", option.Byhour)
	result = appendIntsOption(result, "BYMINUTE", option.Byminute)
	result = appendIntsOption(result, "BYSECOND", option.Bysecond)
	result = appendIntsOption(result, "BYEASTER", option.Byeaster)
	return strings.Join(result, ";")
}

// StrToROption converts string to ROption. It rejects rule forms RFC 5545
// forbids; Parser{Lenient: true} accepts what v1.10.0 accepted.
func StrToROption(rfcString string) (*ROption, error) {
	return StrToROptionInLocation(rfcString, time.UTC)
}

// StrToROptionInLocation is same as StrToROption but in case local
// time is supplied as date-time/date field (ex. UNTIL), it is parsed
// as a time in a given location (time zone). It rejects rule forms RFC 5545
// forbids; Parser{Lenient: true} accepts what v1.10.0 accepted.
func StrToROptionInLocation(rfcString string, loc *time.Location) (*ROption, error) {
	return Parser{}.ROption(rfcString, loc)
}

// strToROption receives a shared lexical start when parsing a set. Collect both
// time parts before validating: inline and separate DTSTART order is immaterial.
// Unless lenient, it also applies RFC 5545's value ranges and the conformance
// checks (checkConformance), after every check v1.10.0 made.
func strToROption(rfcString string, loc *time.Location, shared *parsedTime, cfg parseConfig) (*ROption, error) {
	lenient := cfg.lenient
	var lines []string
	if !hasLineBreak(rfcString) {
		// One line, the usual case: no fold, no split and no allocation.
		lines = []string{strings.TrimSpace(rfcString)}
	} else {
		// A separate variable keeps lines from escaping, so the one-line
		// branch above stays free of allocation.
		multi, c, err := readComponents(trimmedLines(rfcString), cfg)
		if err != nil {
			return nil, err
		}
		lines, cfg = multi, c
	}
	var rruleStr, dtstartStr string
	switch len(lines) {
	case 1:
		var err error
		if rruleStr, err = ruleText(lines[0]); err == errNoColon {
			return nil, err
		} else if err != nil {
			return nil, fmt.Errorf("RRULE: %v", err)
		}
	case 2:
		for _, line := range lines {
			name, rest, err := splitContentLine(line)
			if err != nil {
				return nil, err
			}
			switch name {
			case "DTSTART":
				dtstartStr = rest[1:]
			case "RRULE":
				var hasColon bool
				if rruleStr, hasColon, err = propertyValue(rest); err != nil {
					return nil, fmt.Errorf("RRULE: %v", err)
				} else if !hasColon {
					return nil, errNoColon
				}
			default:
				return nil, fmt.Errorf("expect DTSTART but: %s", name)
			}
		}
		if dtstartStr == "" || rruleStr == "" {
			return nil, errors.New("invalid RRULE string")
		}
	default:
		return nil, errors.New("invalid RRULE string")
	}
	result := ROption{}
	freqSet := false
	var start, until *parsedTime
	var untilValue string
	if shared != nil {
		start = shared
		result.Dtstart = shared.snapshot
	}
	setStart := func(value string) error {
		dt, parsed, err := parseDtStart(value, loc, cfg.resolver)
		if err != nil {
			return fmt.Errorf("DTSTART: %v", err)
		}
		if shared != nil && (parsed.form != shared.form || parsed.nominal != shared.nominal || !dt.Equal(shared.snapshot)) {
			return errors.New("DTSTART conflicts with shared DTSTART")
		}
		if shared != nil {
			parsed = shared
			dt = shared.snapshot
		}
		result.Dtstart, start = dt, parsed
		return nil
	}
	if dtstartStr != "" {
		if err := setStart(dtstartStr); err != nil {
			return nil, err
		}
		shared = start
	}
	// parts is only collected for checkConformance, which does not keep it;
	// a rule has at most 16 distinct parts, so the buffer usually suffices.
	var partsBuf [16]rulePart
	parts := partsBuf[:0]
	for _, attr := range strings.Split(rruleStr, ";") {
		keyValue := strings.Split(attr, "=")
		if len(keyValue) != 2 {
			return nil, errors.New("wrong format")
		}
		written, value := keyValue[0], keyValue[1]
		if len(value) == 0 {
			return nil, errors.New(written + " option has no value")
		}
		// RFC 5545 section 2: names and enumerated values are
		// case-insensitive. Numeric values keep their text, so errors about
		// them quote the input as written.
		key := asciiUpper(written)
		switch key {
		case "FREQ", "WKST", "BYDAY", "UNTIL", "DTSTART":
			value = asciiUpper(value)
		}
		if !lenient {
			parts = append(parts, rulePart{key, value})
		}
		var e error
		switch key {
		case "FREQ":
			result.Freq, e = StrToFreq(value)
			freqSet = true
		case "DTSTART":
			e = setStart(value)
		case "INTERVAL":
			result.Interval, e = strconv.Atoi(value)
		case "WKST":
			result.Wkst, e = strToWeekday(value)
		case "COUNT":
			result.Count, e = strconv.Atoi(value)
		case "UNTIL":
			untilValue = value
		case "BYSETPOS":
			result.Bysetpos, e = strToInts(value)
		case "BYMONTH":
			result.Bymonth, e = strToInts(value)
		case "BYMONTHDAY":
			result.Bymonthday, e = strToInts(value)
		case "BYYEARDAY":
			result.Byyearday, e = strToInts(value)
		case "BYWEEKNO":
			result.Byweekno, e = strToInts(value)
		case "BYDAY":
			result.Byweekday, e = strToWeekdays(value)
		case "BYHOUR":
			result.Byhour, e = strToInts(value)
		case "BYMINUTE":
			result.Byminute, e = strToInts(value)
		case "BYSECOND":
			result.Bysecond, e = strToInts(value)
		case "BYEASTER":
			result.Byeaster, e = strToInts(value)
		default:
			return nil, errors.New("unknown RRULE property: " + written)
		}
		if e != nil {
			return nil, e
		}
	}
	if !freqSet {
		// Per RFC 5545, FREQ is mandatory and supposed to be the first
		// parameter. We'll just confirm it exists because we do not
		// have a meaningful default nor a way to confirm if we parsed
		// a value from the options this returns.
		return nil, errors.New("RRULE property FREQ is required")
	}
	if untilValue != "" {
		if start == nil {
			// A fragment has no DTSTART-dependent form semantics. Preserve legacy
			// parsing (including Go's local normalization) and UTC-Z serialization.
			var err error
			result.Until, err = strToTimeInLoc(untilValue, loc)
			if err != nil {
				return nil, fmt.Errorf("UNTIL: %v", err)
			}
		} else {
			var err error
			result.Until, until, err = parseDtStart(untilValue, loc, nil)
			if err != nil {
				return nil, fmt.Errorf("UNTIL: %v", err)
			}
			if err = validateTimePair(start, until); err != nil {
				return nil, err
			}
		}
	}
	if !lenient {
		// RFC 5545 allows a leap second (BYSECOND=60), which NewRRule rejects.
		if err := validateRanges(result, 60); err != nil {
			return nil, err
		}
		if err := checkConformance(parts, result.Freq); err != nil {
			return nil, err
		}
	}
	result.setParsedStart(start)
	result.setParsedUntil(until)
	return &result, nil
}

func validateTimePair(start, until *parsedTime) error {
	want := start.form
	if want == timeFormTZID {
		want = timeFormUTC
	}
	if until.form != want {
		return errors.New("UNTIL value type/time form must match DTSTART (UTC UNTIL required for UTC/TZID DTSTART)")
	}
	return nil
}

func (r *RRule) String() string {
	return r.OrigOptions.String()
}

func (set *Set) String() string {
	res := set.Recurrence()
	return strings.Join(res, "\n")
}

// StrToRRule converts string to RRule. It rejects rule forms RFC 5545
// forbids; Parser{Lenient: true} accepts what v1.10.0 accepted.
func StrToRRule(rfcString string) (*RRule, error) {
	option, e := StrToROption(rfcString)
	if e != nil {
		return nil, e
	}
	return NewRRule(*option)
}

// StrToRRuleSet converts string to RRuleSet. It rejects rule forms RFC 5545
// forbids; Parser{Lenient: true} accepts what v1.10.0 accepted.
func StrToRRuleSet(s string) (*Set, error) {
	return Parser{}.RRuleSet(s)
}

// StrSliceToRRuleSet converts given str slice to RRuleSet
// In case there is a time met in any rule without specified time zone, when
// it is parsed in UTC (see StrSliceToRRuleSetInLoc). It rejects rule forms
// RFC 5545 forbids; Parser{Lenient: true} accepts what v1.10.0 accepted.
func StrSliceToRRuleSet(ss []string) (*Set, error) {
	return StrSliceToRRuleSetInLoc(ss, time.UTC)
}

// StrSliceToRRuleSetInLoc is same as StrSliceToRRuleSet, but by default parses local times
// in specified default location. It rejects rule forms RFC 5545 forbids;
// Parser{Lenient: true} accepts what v1.10.0 accepted.
func StrSliceToRRuleSetInLoc(ss []string, defaultLoc *time.Location) (*Set, error) {
	return Parser{}.RRuleSetFromLines(ss, defaultLoc)
}

// strSliceToRRuleSet parses a set from content lines (see logicalLines and
// elementLines).
func strSliceToRRuleSet(lines []string, defaultLoc *time.Location, cfg parseConfig) (*Set, error) {
	if len(lines) == 0 {
		return &Set{}, nil
	}
	lines, cfg, err := readComponents(lines, cfg)
	if err != nil {
		return nil, err
	}

	set := Set{}
	var sharedStart *parsedTime
	// DTSTART is a component property, not a positional prerequisite. Collect it
	// before any rule so ignored/overwritten rules undergo the same pair check.
	for _, line := range lines {
		name, rest, err := splitContentLine(line)
		if err != nil {
			return nil, err
		}
		if name == "DTSTART" && sharedStart == nil {
			dt, parsed, err := parseDtStart(rest[1:], defaultLoc, cfg.resolver)
			if err != nil {
				return nil, fmt.Errorf("DTSTART: %v", err)
			}
			defaultLoc, sharedStart = dt.Location(), parsed
			set.dtStart(dt, parsed)
		}
	}

	for _, line := range lines {
		name, rest, err := splitContentLine(line)
		if err != nil {
			return nil, err
		}
		rule := rest[1:]

		switch name {
		case "RRULE":
			value, hasColon, err := propertyValue(rest)
			if err != nil {
				return nil, fmt.Errorf("RRULE: %w", err)
			}
			rOpt, err := strToROption(value, defaultLoc, sharedStart, cfg)
			if err != nil {
				return nil, fmt.Errorf("invalid RRULE line %q: %w", line, err)
			}
			r, err := NewRRule(*rOpt)
			if err != nil {
				return nil, fmt.Errorf("invalid RRULE line %q: %w", line, err)
			}
			// Without a colon, the text after the name was read as the rule,
			// as earlier versions did. Lenient parsing keeps that reading.
			if !hasColon && !cfg.lenient {
				return nil, fmt.Errorf("invalid RRULE line %q: %w", line,
					&conformanceError{msg: "RRULE has no ':' before its value", section: "3.1"})
			}

			set.RRule(r)
		case "EXRULE":
			value, _, err := propertyValue(rest)
			if err != nil {
				return nil, fmt.Errorf("EXRULE: %v", err)
			}
			// EXRULE remains ignored. Only its time parts participate in the
			// legacy consistency check; unrelated ignored properties stay so.
			// The keys match case-sensitively, as in v1.11.1, so the check
			// covers exactly the EXRULE text it covered before.
			parts := []string{"FREQ=DAILY"}
			for _, attr := range strings.Split(value, ";") {
				key := strings.SplitN(attr, "=", 2)[0]
				if key == "DTSTART" || key == "UNTIL" {
					parts = append(parts, attr)
				}
			}
			// EXRULE parsing is always lenient: its validation is unchanged.
			if _, err := strToROption(strings.Join(parts, ";"), defaultLoc, sharedStart, parseConfig{lenient: true}); err != nil {
				return nil, fmt.Errorf("EXRULE: %v", err)
			}
		case "RDATE", "EXDATE":
			// Only RDATE in rule-set text accepts VALUE=PERIOD (period.go).
			ts, parsed, err := parseDates(rule, defaultLoc, cfg.resolver, name == "RDATE")
			if err != nil {
				_, period := err.(*periodError)
				if _, ok := err.(unsupportedValueError); ok || period || err == errUnterminatedQuote {
					// These errors name the property.
					return nil, fmt.Errorf("%s: %w", name, err)
				}
				return nil, fmt.Errorf("strToDates failed: %v", err)
			}
			for i, t := range ts {
				if name == "RDATE" {
					set.rDate(t, parsedAt(parsed, i))
				} else {
					set.exDate(t, parsedAt(parsed, i))
				}
			}
		}
	}

	return &set, nil
}

// readComponents reads content lines by component (splitComponents) and
// compiles every VTIMEZONE they hold, once, before any property is read, so
// a VTIMEZONE may follow the lines that use it and one that fails to compile
// fails the parse even when nothing uses it. It returns the candidate
// component's property lines and cfg with the compiled zones ahead of its
// resolver. Text with no BEGIN or END line is returned unchanged, with cfg.
func readComponents(lines []string, cfg parseConfig) ([]string, parseConfig, error) {
	props, zones, _, err := splitComponents(lines)
	if err != nil {
		return nil, cfg, err
	}
	if len(zones) > 0 {
		table, err := compileZones(zones)
		if err != nil {
			return nil, cfg, err
		}
		// A zone whose TZID no TZID parameter can hold is not registered:
		// String() could not write a rule in it back as readable text. A
		// TZID parameter with that name resolves as it did before VTIMEZONE
		// support.
		for name := range table {
			if !writableTZID(name) {
				delete(table, name)
			}
		}
		cfg.resolver = withZones(table, cfg.resolver)
	}
	return props, cfg, nil
}

// https://tools.ietf.org/html/rfc5545#section-3.3.5
// DTSTART:19970714T133000                       ; Local time
// DTSTART:19970714T173000Z                      ; UTC time
// DTSTART;TZID=America/New_York:19970714T133000 ; Local time and time zone reference
//
// A location name containing ';', ':' or ',' is quoted (tzidParam). A
// location named UTC is written with Z only while its offset is zero; with
// another offset (a VTIMEZONE may define the name UTC) it is written with
// its TZID and local time, which names the same instant.
func timeToRFCDatetimeStr(time time.Time) string {
	if time.Location().String() != "UTC" {
		return fmt.Sprintf(";TZID=%s:%s", tzidParam(time.Location().String()), time.Format(LocalDateTimeFormat))
	}
	if _, offset := time.Zone(); offset != 0 {
		return fmt.Sprintf(";TZID=UTC:%s", time.Format(LocalDateTimeFormat))
	}
	return fmt.Sprintf(":%s", time.Format(DateTimeFormat))
}

// StrToDates parses the value of an RDATE or EXDATE property, with VALUE=DATE
// or VALUE=DATE-TIME values. VALUE=PERIOD is rejected: a period's end has no
// place in a []time.Time, so read period RDATEs into a set with Parser.RRuleSet.
// Accepts string with format: "VALUE=DATE-TIME;[TZID=...]:{time},{time},...,{time}"
// or simply "{time},{time},...{time}" and parses it to array of dates
// In case no time zone specified in str, when all dates are parsed in UTC
func StrToDates(str string) (ts []time.Time, err error) {
	return StrToDatesInLoc(str, time.UTC)
}

// StrToDatesInLoc same as StrToDates but it consideres default location to parse dates in
// in case no location specified with TZID parameter
func StrToDatesInLoc(str string, defaultLoc *time.Location) (ts []time.Time, err error) {
	ts, _, err = parseDates(unfold(str), defaultLoc, nil, false)
	return ts, err
}

// parseDates reads RDATE or EXDATE text, "params:value,value" or
// "value,value", and returns each time with its lexical form. Parameters other
// than TZID and VALUE are ignored; names and VALUE are case-insensitive, and
// quoted values are unquoted.
//
// The metadata slice is nil, or holds an entry for each value: nil unless the
// value's metadata can change its output (affectsOutput), so ordinary UTC and
// zoned values cost no allocation.
//
// With allowPeriod, VALUE=PERIOD is accepted and its values are read by
// parsePeriods; otherwise it is an unsupportedValueError, as before.
func parseDates(str string, defaultLoc *time.Location, resolver TZIDResolver, allowPeriod bool) ([]time.Time, []*parsedTime, error) {
	str = strings.TrimRight(str, "\r\n")
	params, value, hasParams, err := splitParamsValue(str)
	if err != nil {
		// Callers name the property.
		return nil, nil, err
	}
	var ps []string
	period := false
	if hasParams {
		ps = splitParams(params)
		if allowPeriod {
			if period, err = periodValueParams(ps); err != nil {
				return nil, nil, err
			}
		}
	}
	if strings.IndexByte(value, ':') >= 0 {
		if period {
			return nil, nil, newPeriodError("bad period: %q", value)
		}
		return nil, nil, fmt.Errorf("bad format")
	}
	loc, hasTZID, tzid := defaultLoc, false, ""
	if hasParams {
		for _, param := range ps {
			name, v, ok := paramParts(param)
			switch {
			case !ok:
				err = fmt.Errorf("unsupported: %v", param)
			case name == "TZID":
				var fromResolver bool
				loc, fromResolver, err = loadTZID(v, resolver)
				hasTZID, tzid = true, ""
				if fromResolver {
					tzid = v
				}
			case name == "VALUE":
				if u := asciiUpper(v); u != "DATE-TIME" && u != "DATE" && !(period && u == "PERIOD") {
					// Callers name the property.
					return nil, nil, unsupportedValueError{v}
				}
			}
			if err != nil {
				return nil, nil, fmt.Errorf("bad dates param: %s", err.Error())
			}
		}
	}
	if period {
		return parsePeriods(asciiUpper(value), loc, hasTZID, tzid)
	}
	values := strings.Split(asciiUpper(value), ",")
	ts := make([]time.Time, len(values))
	var parsed []*parsedTime
	for i, datestr := range values {
		t, err := strToTimeInLoc(datestr, loc)
		if err != nil {
			return nil, nil, fmt.Errorf("strToTime failed: %v", err)
		}
		if len(datestr) == len(LocalDateTimeFormat) {
			// A local DATE-TIME in a gap uses the offset before it, and one
			// in a fold is its first occurrence, as DTSTART resolves (RFC
			// 5545 section 3.3.5). UTC and DATE values keep the parse above.
			t = civilFromDigits(datestr).explicit(loc)
		}
		ts[i] = t
		form := datesForm(datestr, t, hasTZID)
		form.tzid = tzid
		if form.affectsOutput() {
			if parsed == nil {
				parsed = make([]*parsedTime, len(values))
			}
			parsed[i] = &form
		}
	}
	return ts, parsed, nil
}

// datesForm records how an RDATE or EXDATE value was written.
func datesForm(datestr string, t time.Time, hasTZID bool) parsedTime {
	form := timeFormFloating
	switch {
	case len(datestr) == len(DateFormat):
		form = timeFormDate
	case strings.HasSuffix(datestr, "Z"):
		form = timeFormUTC
	case hasTZID:
		form = timeFormTZID
	}
	return parsedTime{form: form, nominal: civilFromDigits(datestr), location: t.Location(), snapshot: t, hasTZID: hasTZID}
}

// civilFromDigits reads the civil fields of a DATE or DATE-TIME value that
// strToTimeInLoc has already accepted, before any zone adjusts them.
func civilFromDigits(s string) civilFields {
	n := func(from, to int) int {
		v := 0
		for i := from; i < to; i++ {
			v = v*10 + int(s[i]-'0')
		}
		return v
	}
	c := civilFields{year: n(0, 4), month: time.Month(n(4, 6)), day: n(6, 8)}
	if len(s) >= len(LocalDateTimeFormat) {
		c.hour, c.minute, c.second = n(9, 11), n(11, 13), n(13, 15)
	}
	return c
}

// processRRuleName processes the name of an RRule off a multi-line RRule set
func processRRuleName(line string) (string, error) {
	name, _, err := splitContentLine(line)
	return name, err
}

// StrToDtStart accepts string with format: "(TZID={timezone}:)?{time}" and parses it to a date
// may be used to parse DTSTART rules, without the DTSTART; part.
func StrToDtStart(str string, defaultLoc *time.Location) (time.Time, error) {
	t, _, err := parseDtStart(unfold(str), defaultLoc, nil)
	return t, err
}

// parseDtStart preserves nominal civil fields before Go can normalize a gap.
// Lexical form is retained separately from its evaluation location.
func parseDtStart(str string, defaultLoc *time.Location, resolver TZIDResolver) (time.Time, *parsedTime, error) {
	params, value, hasParams, err := splitParamsValue(strings.TrimRight(str, "\r\n"))
	if err != nil {
		// Callers name the property.
		return time.Time{}, nil, err
	}
	if strings.IndexByte(value, ':') >= 0 {
		return time.Time{}, nil, errors.New("DTSTART bad format")
	}
	value = asciiUpper(value)
	loc, form := defaultLoc, timeFormFloating
	declared, hasTZID, tzid := "", false, ""
	if hasParams {
		for _, param := range splitParams(params) {
			name, v, ok := paramParts(param)
			switch {
			case !ok:
				return time.Time{}, nil, fmt.Errorf("DTSTART unsupported parameter: %s", param)
			case name == "TZID":
				var fromResolver bool
				var err error
				loc, fromResolver, err = loadTZID(v, resolver)
				if err != nil {
					return time.Time{}, nil, err
				}
				hasTZID, tzid = true, ""
				if fromResolver {
					tzid = v
				}
			case name == "VALUE":
				u := asciiUpper(v)
				if u != "DATE" && u != "DATE-TIME" {
					// Callers name the property.
					return time.Time{}, nil, unsupportedValueError{v}
				}
				declared = u
			}
			// Other parameters, including X- names, are ignored (RFC 5545
			// section 3.2).
		}
	}
	if len(value) == len(DateFormat) {
		form = timeFormDate
	} else if strings.HasSuffix(value, "Z") {
		form = timeFormUTC
	} else if hasTZID {
		form = timeFormTZID
	}
	if hasTZID && (form == timeFormDate || form == timeFormUTC) {
		return time.Time{}, nil, errors.New("TZID must not be applied to DATE or UTC DTSTART")
	}
	if declared == "DATE" && form != timeFormDate || declared == "DATE-TIME" && form == timeFormDate {
		return time.Time{}, nil, errors.New("DTSTART VALUE parameter does not match value type")
	}
	// Validate calendar fields numerically in UTC before interpreting the exact
	// evaluation location. Retain the nominal tuple across gap normalization.
	nominal, err := strToTimeInLoc(value, time.UTC)
	if err != nil {
		return time.Time{}, nil, fmt.Errorf("DTSTART: %v", err)
	}
	if form == timeFormUTC {
		loc = time.UTC
	}
	fields := civilFromTime(nominal)
	instant := fields.explicit(loc)
	return instant, &parsedTime{form: form, nominal: fields, location: loc, snapshot: instant, hasTZID: hasTZID, tzid: tzid}, nil
}

func parsedStartString(t time.Time, p *parsedTime) string {
	if !p.valid(t) {
		return timeToRFCDatetimeStr(t)
	}
	switch p.form {
	case timeFormDate:
		return ";VALUE=DATE:" + p.nominal.utc().Format(DateFormat)
	case timeFormFloating:
		return ":" + p.nominal.utc().Format(LocalDateTimeFormat)
	case timeFormTZID:
		name := p.location.String()
		if p.tzid != "" {
			name = tzidParam(p.tzid)
		}
		return ";TZID=" + name + ":" + p.nominal.utc().Format(LocalDateTimeFormat)
	default:
		return ":" + p.nominal.utc().Format(DateTimeFormat)
	}
}
func parsedUntilString(t time.Time, p *parsedTime) string {
	if !p.valid(t) {
		return timeToStr(t)
	}
	switch p.form {
	case timeFormDate:
		return p.nominal.utc().Format(DateFormat)
	case timeFormFloating:
		return p.nominal.utc().Format(LocalDateTimeFormat)
	default:
		return timeToStr(t)
	}
}

// parseTZID loads the location a TZID parameter value names.
func parseTZID(name string) (*time.Location, error) {
	if name == "" {
		return nil, fmt.Errorf("bad TZID parameter format")
	}
	return time.LoadLocation(name)
}

// rulePart is one NAME=value part of an RRULE as written.
type rulePart struct{ name, value string }

func nonConforming(format string, args ...interface{}) error {
	return &conformanceError{msg: fmt.Sprintf(format, args...)}
}

// Rule part slots for checkConformance.
const (
	partFreq = iota
	partUntil
	partCount
	partInterval
	partBysecond
	partByminute
	partByhour
	partByday
	partBymonthday
	partByyearday
	partByweekno
	partBymonth
	partBysetpos
	partWkst
	partDtstart
	partByeaster
	numParts
)

func partIndex(name string) int {
	switch name {
	case "FREQ":
		return partFreq
	case "UNTIL":
		return partUntil
	case "COUNT":
		return partCount
	case "INTERVAL":
		return partInterval
	case "BYSECOND":
		return partBysecond
	case "BYMINUTE":
		return partByminute
	case "BYHOUR":
		return partByhour
	case "BYDAY":
		return partByday
	case "BYMONTHDAY":
		return partBymonthday
	case "BYYEARDAY":
		return partByyearday
	case "BYWEEKNO":
		return partByweekno
	case "BYMONTH":
		return partBymonth
	case "BYSETPOS":
		return partBysetpos
	case "WKST":
		return partWkst
	case "DTSTART":
		return partDtstart
	case "BYEASTER":
		return partByeaster
	}
	return -1
}

// checkConformance reports the first rule form RFC 5545 section 3.3.10 forbids
// that the parse above accepted. The order is fixed: a repeated part; a value
// that breaks the part's grammar; COUNT and INTERVAL values; COUNT with UNTIL;
// the FREQ and BY combinations in the RFC's order; BYSETPOS on its own.
// BYHOUR, BYMINUTE and BYSECOND with a DATE DTSTART are not rejected: the RFC
// says such parts are to be ignored, and v1.10.0 behaviour is kept.
func checkConformance(parts []rulePart, freq Frequency) error {
	var values [numParts]string
	var seen uint32
	for _, p := range parts {
		i := partIndex(p.name)
		if i < 0 {
			continue
		}
		if seen&(1<<i) != 0 {
			return nonConforming("%s appears more than once (%s=%s, then %s=%s); each rule part may appear only once",
				p.name, p.name, values[i], p.name, p.value)
		}
		seen |= 1 << i
		values[i] = p.value
	}
	first := func(i int) (string, bool) { return values[i], seen&(1<<i) != 0 }
	for _, p := range parts {
		if err := checkValueGrammar(p); err != nil {
			return err
		}
	}
	if v, ok := first(partCount); ok && (!allDigits(v) || freeOfNonZero(v)) {
		return nonConforming("COUNT=%s is not allowed; COUNT must be a whole number of 1 or more, because DTSTART counts as the first occurrence", v)
	}
	if v, ok := first(partInterval); ok && (!allDigits(v) || freeOfNonZero(v)) {
		return nonConforming("INTERVAL=%s is not allowed; INTERVAL must be a whole number of 1 or more", v)
	}
	if c, ok := first(partCount); ok {
		if u, ok := first(partUntil); ok {
			return nonConforming("COUNT=%s and UNTIL=%s cannot both be used; end the rule either after a number of occurrences (COUNT) or at a time (UNTIL)", c, u)
		}
	}
	freqValue, _ := first(partFreq)
	if v, ok := first(partByweekno); ok && freq != YEARLY {
		return nonConforming("BYWEEKNO=%s cannot be used with %s; BYWEEKNO only works with FREQ=YEARLY", v, "FREQ="+freqValue)
	}
	if v, ok := first(partByyearday); ok && (freq == DAILY || freq == WEEKLY || freq == MONTHLY) {
		return nonConforming("BYYEARDAY=%s cannot be used with %s; use it with FREQ=YEARLY, HOURLY, MINUTELY or SECONDLY", v, "FREQ="+freqValue)
	}
	if v, ok := first(partBymonthday); ok && freq == WEEKLY {
		return nonConforming("BYMONTHDAY=%s cannot be used with %s; choose another frequency, or use BYDAY to pick weekdays", v, "FREQ="+freqValue)
	}
	if v, ok := first(partByday); ok {
		if item := firstNumberedWeekday(v); item != "" {
			day := item[len(item)-2:]
			if freq != MONTHLY && freq != YEARLY {
				return nonConforming("BYDAY=%s uses a numbered weekday (%s), which needs FREQ=MONTHLY or FREQ=YEARLY; with %s write the weekday without a number (%s)", v, item, "FREQ="+freqValue, day)
			}
			if _, weekno := first(partByweekno); weekno && freq == YEARLY {
				return nonConforming("BYDAY=%s uses a numbered weekday (%s), which cannot be combined with BYWEEKNO; write the weekday without a number (%s)", v, item, day)
			}
		}
	}
	if v, ok := first(partBysetpos); ok {
		other := false
		const byParts = 1<<partBymonth | 1<<partByweekno | 1<<partByyearday | 1<<partBymonthday |
			1<<partByday | 1<<partByhour | 1<<partByminute | 1<<partBysecond | 1<<partByeaster
		other = seen&byParts != 0
		if !other {
			return nonConforming("BYSETPOS=%s needs another BY rule part, such as BYDAY or BYMONTHDAY, to choose from", v)
		}
	}
	return nil
}

// numberGrammar is the RFC 5545 section 3.3.10 production of a numeric BY
// part: whether a sign is allowed, the most digits, and the guidance a
// rejection gives.
type numberSyntax struct {
	signed    bool
	maxDigits int
	guidance  string
}

func numberGrammar(name string) (numberSyntax, bool) {
	switch name {
	case "BYSECOND":
		return numberSyntax{false, 2, "write a number from 0 to 60 without a sign, using one or two digits"}, true
	case "BYMINUTE":
		return numberSyntax{false, 2, "write a number from 0 to 59 without a sign, using one or two digits"}, true
	case "BYHOUR":
		return numberSyntax{false, 2, "write a number from 0 to 23 without a sign, using one or two digits"}, true
	case "BYMONTH":
		return numberSyntax{false, 2, "write a number from 1 to 12 without a sign, using one or two digits"}, true
	case "BYMONTHDAY":
		return numberSyntax{true, 2, "write a number from 1 to 31 or -1 to -31, using one or two digits"}, true
	case "BYWEEKNO":
		return numberSyntax{true, 2, "write a number from 1 to 53 or -1 to -53, using one or two digits"}, true
	case "BYYEARDAY":
		return numberSyntax{true, 3, "write a number from 1 to 366 or -1 to -366, using one to three digits"}, true
	case "BYSETPOS":
		return numberSyntax{true, 3, "write a number from 1 to 366 or -1 to -366, using one to three digits"}, true
	}
	return numberSyntax{}, false
}

func checkValueGrammar(p rulePart) error {
	if g, ok := numberGrammar(p.name); ok {
		for rest := p.value; ; {
			item, more := nextItem(&rest)
			if !numberMatches(item, g.signed, g.maxDigits) {
				return nonConforming("%s=%s is not a valid %s value%s; %s", p.name, p.value, p.name, itemNote(p.value, item), g.guidance)
			}
			if !more {
				return nil
			}
		}
	}
	switch p.name {
	case "BYDAY":
		for rest := p.value; ; {
			item, more := nextItem(&rest)
			n := item[:len(item)-2] // strToWeekday accepted it: it ends in a weekday
			if n != "" && (!numberMatches(n, true, 2) || freeOfNonZero(n)) {
				return nonConforming("BYDAY=%s is not a valid weekday (%s); a weekday number must be 1 to 53 or -1 to -53, using one or two digits, or omitted", p.value, item)
			}
			if !more {
				break
			}
		}
	case "WKST":
		if len(p.value) != 2 {
			return nonConforming("WKST=%s is not a valid WKST value; WKST takes a weekday without a number, such as MO", p.value)
		}
	}
	return nil
}

// nextItem returns the next comma-separated item of *rest and advances it;
// more reports whether another item follows.
func nextItem(rest *string) (item string, more bool) {
	if i := strings.IndexByte(*rest, ','); i >= 0 {
		item, *rest = (*rest)[:i], (*rest)[i+1:]
		return item, true
	}
	return *rest, false
}

func itemNote(value, item string) string {
	if len(item) == len(value) {
		return ""
	}
	return " (" + item + ")"
}

// numberMatches reports whether s is an optional sign (when signed) followed
// by one to maxDigits ASCII digits.
func numberMatches(s string, signed bool, maxDigits int) bool {
	if signed && s != "" && (s[0] == '+' || s[0] == '-') {
		s = s[1:]
	}
	return s != "" && len(s) <= maxDigits && allDigits(s)
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// freeOfNonZero reports whether a number as written has no digit other than 0.
func freeOfNonZero(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= '1' && s[i] <= '9' {
			return false
		}
	}
	return true
}

// firstNumberedWeekday returns the first BYDAY item with a number, as written.
func firstNumberedWeekday(value string) string {
	for rest := value; ; {
		item, more := nextItem(&rest)
		if len(item) > 2 {
			return item
		}
		if !more {
			return ""
		}
	}
}

// parseConfig carries a Parser's settings to the parse functions.
type parseConfig struct {
	lenient  bool
	resolver TZIDResolver
}

// unsupportedValueError reports a VALUE parameter other than DATE or
// DATE-TIME, as written.
type unsupportedValueError struct{ value string }

func (e unsupportedValueError) Error() string { return "unsupported VALUE=" + e.value }

// errUnterminatedQuote reports a quoted parameter value with no closing quote.
var errUnterminatedQuote = errors.New("unterminated quoted parameter value")

// logicalLines splits text into RFC 5545 content lines (section 3.1). A line
// ends at CRLF, LF or a bare CR. A line break followed by one space or tab is
// a fold: the break and that one character are removed. Lines are returned
// untrimmed. The scan works on bytes, so a fold that splits a multi-octet
// UTF-8 sequence rejoins it.
func logicalLines(s string) []string {
	if plainLines(s) {
		return strings.Split(s, "\n")
	}
	var lines []string
	var folded []byte // the current line's text before its last fold, if any
	start := 0
	for i := 0; i < len(s); {
		c := s[i]
		if c != '\r' && c != '\n' {
			i++
			continue
		}
		next := i + 1
		if c == '\r' && next < len(s) && s[next] == '\n' {
			next++
		}
		if next < len(s) && (s[next] == ' ' || s[next] == '\t') {
			folded = append(folded, s[start:i]...)
			start = next + 1
			i = start
			continue
		}
		lines = append(lines, joinFolded(folded, s[start:i]))
		folded = nil
		start, i = next, next
	}
	return append(lines, joinFolded(folded, s[start:]))
}

// plainElements reports whether every element is already one content line:
// no line break, and no continuation of the element before it.
func plainElements(ss []string) bool {
	for i, el := range ss {
		if hasLineBreak(el) || i > 0 && el != "" && (el[0] == ' ' || el[0] == '\t') {
			return false
		}
	}
	return true
}

// plainLines reports whether s has only LF line endings and no folds, so a
// plain split gives its content lines.
func plainLines(s string) bool {
	if strings.IndexByte(s, '\r') >= 0 {
		return false
	}
	for i := strings.IndexByte(s, '\n'); i >= 0; {
		if i+1 < len(s) && (s[i+1] == ' ' || s[i+1] == '\t') {
			return false
		}
		j := strings.IndexByte(s[i+1:], '\n')
		if j < 0 {
			break
		}
		i += j + 1
	}
	return true
}

// trimmedLines splits text into its content lines after trimming leading and
// trailing white space from the whole text. Folds are removed exactly once,
// before trimming (RFC 5545 section 3.1), so a fold inside leading or trailing
// white space cannot change what is trimmed, and trimming cannot expose a new
// fold.
func trimmedLines(s string) []string {
	if plainLines(s) {
		// No fold: unfolding is the identity.
		return strings.Split(strings.TrimSpace(s), "\n")
	}
	return strings.Split(strings.TrimSpace(strings.Join(logicalLines(s), "\n")), "\n")
}

// hasLineBreak reports whether s contains a CR or an LF.
func hasLineBreak(s string) bool {
	return strings.IndexByte(s, '\n') >= 0 || strings.IndexByte(s, '\r') >= 0
}

// nameEnd returns the index of the first ';' or ':' in s, or -1.
func nameEnd(s string) int {
	for i := 0; i < len(s); i++ {
		if s[i] == ';' || s[i] == ':' {
			return i
		}
	}
	return -1
}

// unfold removes every fold from text: a line break (CRLF, LF or CR)
// followed by one space or tab, together with that one character. Other line
// breaks are kept.
func unfold(s string) string {
	if plainLines(s) {
		// No CR and no line break followed by a space or tab: no fold.
		return s
	}
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '\r' || c == '\n' {
			next := i + 1
			if c == '\r' && next < len(s) && s[next] == '\n' {
				next++
			}
			if next < len(s) && (s[next] == ' ' || s[next] == '\t') {
				i = next
				continue
			}
		}
		b = append(b, c)
	}
	return string(b)
}

func joinFolded(folded []byte, rest string) string {
	if folded == nil {
		return rest
	}
	return string(append(folded, rest...))
}

// elementLines turns RRuleSetFromLines elements into content lines. An
// element may hold several physical lines; one that begins with a space or tab
// continues the previous element, as a fold does. A trailing line ending is
// dropped; a further blank line stays an empty content line.
func elementLines(ss []string) []string {
	if plainElements(ss) {
		return ss
	}
	lines := make([]string, 0, len(ss))
	// tail holds the continuations of the last line, joined once when the
	// line ends, so many continuation elements cost linear time.
	var tail []string
	flush := func() {
		if len(tail) > 0 {
			lines[len(lines)-1] += strings.Join(tail, "")
			tail = tail[:0]
		}
	}
	for _, el := range ss {
		switch {
		case strings.HasSuffix(el, "\r\n"):
			el = el[:len(el)-2]
		case strings.HasSuffix(el, "\n"), strings.HasSuffix(el, "\r"):
			el = el[:len(el)-1]
		}
		continues := len(lines) > 0 && len(el) > 0 && (el[0] == ' ' || el[0] == '\t')
		if !hasLineBreak(el) {
			if continues {
				tail = append(tail, el[1:])
			} else {
				flush()
				lines = append(lines, el)
			}
			continue
		}
		parts := logicalLines(el)
		if continues {
			tail = append(tail, parts[0][1:])
			parts = parts[1:]
		}
		if len(parts) > 0 {
			flush()
			lines = append(lines, parts...)
		}
	}
	flush()
	return lines
}

// splitContentLine returns a content line's ASCII-upper-cased property name and the
// text after it, which starts with ';' (parameters follow) or ':' (the value
// follows). The name is cut from the line as read, so a name whose upper case
// has a different byte length cannot misplace the cut. Errors keep the text of
// earlier versions.
func splitContentLine(line string) (name, rest string, err error) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return "", "", fmt.Errorf("bad format %v", strings.ToUpper(trimmed))
	}
	nameLen := nameEnd(trimmed)
	if nameLen <= 0 || strings.IndexByte(trimmed[:nameLen], '=') >= 0 {
		return "", "", fmt.Errorf("bad format %v", strings.ToUpper(trimmed))
	}
	return asciiUpper(trimmed[:nameLen]), trimmed[nameLen:], nil
}

// propertyValue returns the value of a content line given the text after its
// name: everything after the first colon outside a quoted parameter value.
// Parameters are ignored. Text with parameters but no such colon has no value
// (RFC 5545 section 3.1): it is returned whole with hasColon false, so callers
// can apply the reading of earlier versions or reject it.
func propertyValue(rest string) (value string, hasColon bool, err error) {
	if rest[0] == ':' {
		return rest[1:], true, nil
	}
	_, value, ok, err := splitParamsValue(rest[1:])
	if err != nil {
		return "", false, err
	}
	if !ok {
		return rest[1:], false, nil
	}
	return value, true, nil
}

// errNoColon is the error of v1.11.1 for single-rule text whose RRULE line
// has no colon before its value.
var errNoColon = errors.New("wrong format")

// asciiUpper upper-cases ASCII letters only. RFC 5545 names and enumerated
// values are case-insensitive for US-ASCII letters (RFC 5234 section 2.3);
// strings.ToUpper would also turn U+0131 into I and U+017F into S.
func asciiUpper(s string) string {
	i := 0
	for i < len(s) && (s[i] < 'a' || s[i] > 'z') {
		i++
	}
	if i == len(s) {
		return s
	}
	b := []byte(s)
	for ; i < len(b); i++ {
		if 'a' <= b[i] && b[i] <= 'z' {
			b[i] -= 'a' - 'A'
		}
	}
	return string(b)
}

// splitParamsValue splits "params:value" text at the first colon outside a
// quoted parameter value (RFC 5545 section 3.1). ok is false when there is no
// such colon; value is then the whole text.
func splitParamsValue(s string) (params, value string, ok bool, err error) {
	quoted := false
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '"':
			quoted = !quoted
		case ':':
			if !quoted {
				return s[:i], s[i+1:], true, nil
			}
		}
	}
	if quoted {
		return "", "", false, errUnterminatedQuote
	}
	return "", s, false, nil
}

// splitParams splits a parameter list at semicolons outside quoted values.
func splitParams(s string) []string {
	if strings.IndexByte(s, '"') < 0 {
		return strings.Split(s, ";")
	}
	var params []string
	quoted, start := false, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '"':
			quoted = !quoted
		case ';':
			if !quoted {
				params = append(params, s[start:i])
				start = i + 1
			}
		}
	}
	return append(params, s[start:])
}

// paramParts returns a parameter's upper-cased name and its unquoted value.
// ok is false when the parameter has no name or no '='.
func paramParts(param string) (name, value string, ok bool) {
	eq := strings.IndexByte(param, '=')
	if eq <= 0 {
		return "", "", false
	}
	value = param[eq+1:]
	if len(value) >= 2 && value[0] == '"' && value[len(value)-1] == '"' {
		value = value[1 : len(value)-1]
	} else if strings.IndexByte(value, '"') >= 0 {
		return "", "", false
	}
	return asciiUpper(param[:eq]), value, true
}

// ruleText returns the RRULE value of rule-only input: a bare value, or a
// single RRULE content line, which may carry parameters.
func ruleText(line string) (string, error) {
	trimmed := strings.TrimSpace(line)
	nameLen := nameEnd(trimmed)
	if nameLen <= 0 || strings.IndexByte(trimmed[:nameLen], '=') >= 0 ||
		asciiUpper(trimmed[:nameLen]) != "RRULE" {
		return trimmed, nil
	}
	value, hasColon, err := propertyValue(trimmed[nameLen:])
	if err == nil && !hasColon {
		return "", errNoColon
	}
	return value, err
}
