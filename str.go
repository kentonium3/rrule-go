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
func strToROption(rfcString string, loc *time.Location, shared *parsedTime, lenient bool) (*ROption, error) {
	lines := strings.Split(strings.TrimSpace(rfcString), "\n")
	var rruleStr, dtstartStr string
	switch len(lines) {
	case 1:
		rruleStr = lines[0]
	case 2:
		for _, line := range lines {
			name, err := processRRuleName(line)
			if err != nil {
				return nil, err
			}
			switch name {
			case "DTSTART":
				dtstartStr = line[len(name)+1:]
			case "RRULE":
				rruleStr = line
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
		dt, parsed, err := parseDtStart(value, loc)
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
	rruleStr = strings.TrimPrefix(rruleStr, "RRULE:")
	// parts is only collected for checkConformance, which does not keep it;
	// a rule has at most 16 distinct parts, so the buffer usually suffices.
	var partsBuf [16]rulePart
	parts := partsBuf[:0]
	for _, attr := range strings.Split(rruleStr, ";") {
		keyValue := strings.Split(attr, "=")
		if len(keyValue) != 2 {
			return nil, errors.New("wrong format")
		}
		key, value := keyValue[0], keyValue[1]
		if len(value) == 0 {
			return nil, errors.New(key + " option has no value")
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
			return nil, errors.New("unknown RRULE property: " + key)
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
			result.Until, until, err = parseDtStart(untilValue, loc)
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

func strSliceToRRuleSet(ss []string, defaultLoc *time.Location, lenient bool) (*Set, error) {
	if len(ss) == 0 {
		return &Set{}, nil
	}

	set := Set{}
	var sharedStart *parsedTime
	// DTSTART is a component property, not a positional prerequisite. Collect it
	// before any rule so ignored/overwritten rules undergo the same pair check.
	for _, line := range ss {
		name, err := processRRuleName(line)
		if err != nil {
			return nil, err
		}
		if name == "DTSTART" && sharedStart == nil {
			dt, parsed, err := parseDtStart(line[len(name)+1:], defaultLoc)
			if err != nil {
				return nil, fmt.Errorf("DTSTART: %v", err)
			}
			defaultLoc, sharedStart = dt.Location(), parsed
			set.dtStart(dt, parsed)
		}
	}

	for _, line := range ss {
		name, err := processRRuleName(line)
		if err != nil {
			return nil, err
		}
		rule := line[len(name)+1:]

		switch name {
		case "RRULE":
			rOpt, err := strToROption(rule, defaultLoc, sharedStart, lenient)
			if err != nil {
				return nil, fmt.Errorf("invalid RRULE line %q: %w", line, err)
			}
			r, err := NewRRule(*rOpt)
			if err != nil {
				return nil, fmt.Errorf("invalid RRULE line %q: %w", line, err)
			}

			set.RRule(r)
		case "EXRULE":
			// EXRULE remains ignored. Only its time parts participate in the
			// legacy consistency check; unrelated ignored properties stay so.
			parts := []string{"FREQ=DAILY"}
			for _, attr := range strings.Split(rule, ";") {
				key := strings.SplitN(attr, "=", 2)[0]
				if key == "DTSTART" || key == "UNTIL" {
					parts = append(parts, attr)
				}
			}
			// EXRULE parsing is always lenient: its validation is unchanged.
			if _, err := strToROption(strings.Join(parts, ";"), defaultLoc, sharedStart, true); err != nil {
				return nil, fmt.Errorf("EXRULE: %v", err)
			}
		case "RDATE", "EXDATE":
			ts, err := StrToDatesInLoc(rule, defaultLoc)
			if err != nil {
				return nil, fmt.Errorf("strToDates failed: %v", err)
			}
			for _, t := range ts {
				if name == "RDATE" {
					set.RDate(t)
				} else {
					set.ExDate(t)
				}
			}
		}
	}

	return &set, nil
}

// https://tools.ietf.org/html/rfc5545#section-3.3.5
// DTSTART:19970714T133000                       ; Local time
// DTSTART:19970714T173000Z                      ; UTC time
// DTSTART;TZID=America/New_York:19970714T133000 ; Local time and time zone reference
func timeToRFCDatetimeStr(time time.Time) string {
	if time.Location().String() != "UTC" {
		return fmt.Sprintf(";TZID=%s:%s", time.Location().String(), time.Format(LocalDateTimeFormat))
	}
	return fmt.Sprintf(":%s", time.Format(DateTimeFormat))
}

// StrToDates is intended to parse RDATE and EXDATE properties supporting only
// VALUE=DATE-TIME (DATE and PERIOD are not supported).
// Accepts string with format: "VALUE=DATE-TIME;[TZID=...]:{time},{time},...,{time}"
// or simply "{time},{time},...{time}" and parses it to array of dates
// In case no time zone specified in str, when all dates are parsed in UTC
func StrToDates(str string) (ts []time.Time, err error) {
	return StrToDatesInLoc(str, time.UTC)
}

// StrToDatesInLoc same as StrToDates but it consideres default location to parse dates in
// in case no location specified with TZID parameter
func StrToDatesInLoc(str string, defaultLoc *time.Location) (ts []time.Time, err error) {
	tmp := strings.Split(str, ":")
	if len(tmp) > 2 {
		return nil, fmt.Errorf("bad format")
	}
	loc := defaultLoc
	if len(tmp) == 2 {
		params := strings.Split(tmp[0], ";")
		for _, param := range params {
			if strings.HasPrefix(param, "TZID=") {
				loc, err = parseTZID(param)
			} else if param != "VALUE=DATE-TIME" && param != "VALUE=DATE" {
				err = fmt.Errorf("unsupported: %v", param)
			}
			if err != nil {
				return nil, fmt.Errorf("bad dates param: %s", err.Error())
			}
		}
		tmp = tmp[1:]
	}
	for _, datestr := range strings.Split(tmp[0], ",") {
		t, err := strToTimeInLoc(datestr, loc)
		if err != nil {
			return nil, fmt.Errorf("strToTime failed: %v", err)
		}
		ts = append(ts, t)
	}
	return
}

// processRRuleName processes the name of an RRule off a multi-line RRule set
func processRRuleName(line string) (string, error) {
	line = strings.ToUpper(strings.TrimSpace(line))
	if line == "" {
		return "", fmt.Errorf("bad format %v", line)
	}

	nameLen := strings.IndexAny(line, ";:")
	if nameLen <= 0 {
		return "", fmt.Errorf("bad format %v", line)
	}

	name := line[:nameLen]
	if strings.IndexAny(name, "=") > 0 {
		return "", fmt.Errorf("bad format %v", line)
	}

	return name, nil
}

// StrToDtStart accepts string with format: "(TZID={timezone}:)?{time}" and parses it to a date
// may be used to parse DTSTART rules, without the DTSTART; part.
func StrToDtStart(str string, defaultLoc *time.Location) (time.Time, error) {
	t, _, err := parseDtStart(str, defaultLoc)
	return t, err
}

// parseDtStart preserves nominal civil fields before Go can normalize a gap.
// Lexical form is retained separately from its evaluation location.
func parseDtStart(str string, defaultLoc *time.Location) (time.Time, *parsedTime, error) {
	tmp := strings.Split(str, ":")
	if len(tmp) > 2 {
		return time.Time{}, nil, errors.New("DTSTART bad format")
	}
	loc, form := defaultLoc, timeFormFloating
	value := tmp[0]
	declared, hasTZID := "", false
	if len(tmp) == 2 {
		value = tmp[1]
		for _, param := range strings.Split(tmp[0], ";") {
			switch {
			case strings.HasPrefix(param, "TZID="):
				var err error
				loc, err = parseTZID(param)
				if err != nil {
					return time.Time{}, nil, err
				}
				hasTZID = true
			case param == "VALUE=DATE" || param == "VALUE=DATE-TIME":
				declared = strings.TrimPrefix(param, "VALUE=")
			default:
				return time.Time{}, nil, fmt.Errorf("DTSTART unsupported parameter: %s", param)
			}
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
	return instant, &parsedTime{form: form, nominal: fields, location: loc, snapshot: instant}, nil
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
		return ";TZID=" + p.location.String() + ":" + p.nominal.utc().Format(LocalDateTimeFormat)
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

func parseTZID(s string) (*time.Location, error) {
	if !strings.HasPrefix(s, "TZID=") || len(s) == len("TZID=") {
		return nil, fmt.Errorf("bad TZID parameter format")
	}
	return time.LoadLocation(s[len("TZID="):])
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
