package rrule

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// periodEnd is the end of an RDATE value of type PERIOD (RFC 5545 section
// 3.3.9). It is immutable after parsing, so Set.Clone shares it.
type periodEnd struct {
	// end is the resolved end instant of an explicit end. It may be Go's
	// zero time, so code never tests end.IsZero().
	end time.Time
	// endUTC records that an explicit end was written in UTC.
	endUTC bool
	// duration is a duration end as read, upper-cased with its sign kept.
	// A non-empty duration marks a duration end.
	duration string
}

// periodValue holds a PERIOD value's descriptor and its end, so that parsing
// allocates them together.
type periodValue struct {
	form parsedTime
	end  periodEnd
}

// periodError reports an invalid PERIOD value or VALUE parameter. The set
// parser names the property, as for unsupportedValueError.
type periodError struct{ msg string }

func (e *periodError) Error() string { return e.msg }

// Duration errors; parsePeriods adds the value.
var (
	errBadDuration      = errors.New("bad period duration")
	errNegativeDuration = errors.New("period duration is negative")
	errZeroDuration     = errors.New("period duration is zero")
)

func newPeriodError(format string, args ...interface{}) error {
	return &periodError{msg: fmt.Sprintf(format, args...)}
}

// periodValueParams reports whether an RDATE's parameters declare
// VALUE=PERIOD. With PERIOD, the property must carry exactly one VALUE
// parameter, in either order (RFC 5545 section 3.8.5.2). Without it, the
// parameters are left to the legacy handling, duplicates included.
func periodValueParams(params []string) (bool, error) {
	values, period := 0, false
	for _, param := range params {
		name, v, ok := paramParts(param)
		if !ok || name != "VALUE" {
			continue
		}
		values++
		if asciiUpper(v) == "PERIOD" {
			period = true
		}
	}
	if period && values > 1 {
		return false, newPeriodError("VALUE=PERIOD must be the only VALUE parameter")
	}
	return period, nil
}

// parsePeriods reads the upper-cased value list of an RDATE;VALUE=PERIOD
// property. Each period's start is returned as the RDATE occurrence, with
// metadata that records the end. Endpoints are read like other RDATE
// DATE-TIME values: a UTC value as UTC, a local one in loc with the RFC 5545
// section 3.3.5 gap and fold rule. Validity compares instants.
func parsePeriods(value string, loc *time.Location, hasTZID bool, tzid string) ([]time.Time, []*parsedTime, error) {
	values := strings.Split(value, ",")
	ts := make([]time.Time, len(values))
	parsed := make([]*parsedTime, len(values))
	for i, item := range values {
		slash := strings.IndexByte(item, '/')
		if slash <= 0 || slash == len(item)-1 || strings.IndexByte(item[slash+1:], '/') >= 0 {
			return nil, nil, newPeriodError("bad period %q: want <start>/<end> or <start>/<duration>", item)
		}
		startText, endText := item[:slash], item[slash+1:]
		if len(startText) == len(DateFormat) {
			return nil, nil, newPeriodError("period start is a DATE: %q", item)
		}
		start, ok := periodDateTime(startText, loc)
		if !ok {
			return nil, nil, newPeriodError("bad period start %q", item)
		}
		// The descriptor and its end share one allocation.
		pv := &periodValue{}
		end := &pv.end
		switch endText[0] {
		case 'P', '+', '-':
			if err := checkDuration(endText); err != nil {
				return nil, nil, newPeriodError("%s: %q", err.Error(), item)
			}
			end.duration = endText
		default:
			if len(endText) == len(DateFormat) {
				return nil, nil, newPeriodError("period end is a DATE: %q", item)
			}
			if end.end, ok = periodDateTime(endText, loc); !ok {
				return nil, nil, newPeriodError("bad period end %q", item)
			}
			if !end.end.After(start) {
				return nil, nil, newPeriodError("period end is not after its start: %q", item)
			}
			end.endUTC = len(endText) == len(DateTimeFormat)
		}
		ts[i] = start
		pv.form = datesForm(startText, start, hasTZID)
		pv.form.tzid = tzid
		pv.form.period = end
		parsed[i] = &pv.form
	}
	return ts, parsed, nil
}

// periodDateTime reads a period endpoint: a DATE-TIME in UTC (with Z) or a
// local DATE-TIME in loc, resolved as other RDATE DATE-TIME values are.
func periodDateTime(s string, loc *time.Location) (time.Time, bool) {
	if len(s) != len(LocalDateTimeFormat) && len(s) != len(DateTimeFormat) {
		return time.Time{}, false
	}
	t, err := strToTimeInLoc(s, loc)
	if err != nil {
		return time.Time{}, false
	}
	if len(s) == len(LocalDateTimeFormat) {
		t = civilFromDigits(s).explicit(loc)
	}
	return t, true
}

// checkDuration validates an upper-cased duration against the RFC 5545
// section 3.3.6 grammar, and requires it to be positive:
//
//	dur-value  = (["+"] / "-") "P" (dur-date / dur-time / dur-week)
//	dur-date   = dur-day [dur-time]
//	dur-time   = "T" (dur-hour / dur-minute / dur-second)
//	dur-week   = 1*DIGIT "W"
//	dur-hour   = 1*DIGIT "H" [dur-minute]
//	dur-minute = 1*DIGIT "M" [dur-second]
//	dur-second = 1*DIGIT "S"
//	dur-day    = 1*DIGIT "D"
//
// The digits are never converted to a number, so no length can overflow.
func checkDuration(s string) error {
	bad := errBadDuration
	i := 0
	negative := false
	if s[0] == '+' || s[0] == '-' {
		negative = s[0] == '-'
		i++
	}
	if i >= len(s) || s[i] != 'P' {
		return bad
	}
	i++
	nonZero := false
	// component reads 1*DIGIT followed by a unit, and returns the unit.
	component := func() byte {
		from := i
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			if s[i] != '0' {
				nonZero = true
			}
			i++
		}
		if i == from || i == len(s) {
			return 0
		}
		i++
		return s[i-1]
	}
	// timePart reads dur-time after its "T": H, M and S in that order, each
	// optional only after the first, and none skipped.
	timePart := func() bool {
		units := "HMS"
		u := component()
		at := strings.IndexByte(units, u)
		if u == 0 || at < 0 {
			return false
		}
		for i < len(s) {
			if at+1 >= len(units) || component() != units[at+1] {
				return false
			}
			at++
		}
		return true
	}
	if i >= len(s) {
		return bad
	}
	ok := false
	if s[i] == 'T' {
		i++
		ok = timePart()
	} else {
		switch component() {
		case 'W':
			ok = i == len(s)
		case 'D':
			ok = true
			if i < len(s) {
				if s[i] != 'T' {
					return bad
				}
				i++
				ok = timePart()
			}
		}
	}
	switch {
	case !ok:
		return bad
	case negative:
		return errNegativeDuration
	case !nonZero:
		return errZeroDuration
	}
	return nil
}

// periodValueString writes an RDATE value of type PERIOD:
// the start as dateTimeValue writes it, then the end. A duration is written
// as read. An explicit end is written in UTC when it was read in UTC or the
// start is written in UTC; otherwise as its local time in the start's
// written location, which reads back to the same instant.
func (set *Set) periodValueString(t time.Time, p *parsedTime) string {
	params, value := set.dateTimeValue(t, p)
	end := p.period.duration
	if end == "" {
		if params == "" || p.period.endUTC {
			end = p.period.end.UTC().Format(DateTimeFormat)
		} else {
			end = p.period.end.In(t.Location()).Format(LocalDateTimeFormat)
		}
	}
	return ";VALUE=PERIOD" + params + ":" + value + "/" + end
}
