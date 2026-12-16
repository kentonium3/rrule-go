// 2017-2022, Teambition. All rights reserved.

package rrule

import (
	"errors"
	"fmt"
	"sort"
	"time"
)

// Every mask is 7 days longer to handle cross-year weekly periods.
var (
	M366MASK     []int
	M365MASK     []int
	MDAY366MASK  []int
	MDAY365MASK  []int
	NMDAY366MASK []int
	NMDAY365MASK []int
	WDAYMASK     []int
	M366RANGE    = []int{0, 31, 60, 91, 121, 152, 182, 213, 244, 274, 305, 335, 366}
	M365RANGE    = []int{0, 31, 59, 90, 120, 151, 181, 212, 243, 273, 304, 334, 365}
)

func init() {
	M366MASK = concat(repeat(1, 31), repeat(2, 29), repeat(3, 31),
		repeat(4, 30), repeat(5, 31), repeat(6, 30), repeat(7, 31),
		repeat(8, 31), repeat(9, 30), repeat(10, 31), repeat(11, 30),
		repeat(12, 31), repeat(1, 7))
	M365MASK = concat(M366MASK[:59], M366MASK[60:])
	M29, M30, M31 := rang(1, 30), rang(1, 31), rang(1, 32)
	MDAY366MASK = concat(M31, M29, M31, M30, M31, M30, M31, M31, M30, M31, M30, M31, M31[:7])
	MDAY365MASK = concat(MDAY366MASK[:59], MDAY366MASK[60:])
	M29, M30, M31 = rang(-29, 0), rang(-30, 0), rang(-31, 0)
	NMDAY366MASK = concat(M31, M29, M31, M30, M31, M30, M31, M31, M30, M31, M30, M31, M31[:7])
	NMDAY365MASK = concat(NMDAY366MASK[:31], NMDAY366MASK[32:])
	for i := 0; i < 55; i++ {
		WDAYMASK = append(WDAYMASK, []int{0, 1, 2, 3, 4, 5, 6}...)
	}
}

// Frequency denotes the period on which the rule is evaluated.
type Frequency int

// Constants
const (
	YEARLY Frequency = iota
	MONTHLY
	WEEKLY
	DAILY
	HOURLY
	MINUTELY
	SECONDLY
)

// Weekday specifying the nth weekday.
// Field N could be positive or negative (like MO(+2) or MO(-3).
// Not specifying N (0) is the same as specifying +1.
type Weekday struct {
	weekday int
	n       int
}

// Nth return the nth weekday
// __call__ - Cannot call the object directly,
// do it through e.g. TH.nth(-1) instead,
func (wday *Weekday) Nth(n int) Weekday {
	return Weekday{wday.weekday, n}
}

// N returns index of the week, e.g. for 3MO, N() will return 3
func (wday *Weekday) N() int {
	return wday.n
}

// Day returns index of the day in a week (0 for MO, 6 for SU)
func (wday *Weekday) Day() int {
	return wday.weekday
}

// Weekdays
var (
	MO = Weekday{weekday: 0}
	TU = Weekday{weekday: 1}
	WE = Weekday{weekday: 2}
	TH = Weekday{weekday: 3}
	FR = Weekday{weekday: 4}
	SA = Weekday{weekday: 5}
	SU = Weekday{weekday: 6}
)

// ROption offers options to construct a RRule instance.
// For performance, it is strongly recommended providing explicit ROption.Dtstart, which defaults to `time.Now().UTC().Truncate(time.Second)`.
type ROption struct {
	Freq       Frequency
	Dtstart    time.Time
	Interval   int
	Wkst       Weekday
	Count      int
	Until      time.Time
	Bysetpos   []int
	Bymonth    []int
	Bymonthday []int
	Byyearday  []int
	Byweekno   []int
	Byweekday  []Weekday
	Byhour     []int
	Byminute   []int
	Bysecond   []int
	Byeaster   []int
	parse      *parseMetadata
}

// RRule offers a small, complete, and very fast, implementation of the recurrence rules
// documented in the iCalendar RFC, including support for caching of results.
type RRule struct {
	OrigOptions             ROption
	Options                 ROption
	freq                    Frequency
	dtstart                 time.Time
	anchor                  civilFields
	interval                int
	wkst                    int
	count                   int
	until                   time.Time
	bysetpos                []int
	bymonth                 []int
	bymonthday, bynmonthday []int
	byyearday               []int
	byweekno                []int
	byweekday               []int
	bynweekday              []Weekday
	byhour                  []int
	byminute                []int
	bysecond                []int
	byeaster                []int
	timeset                 []time.Time
	// empty marks a rule with no occurrences: its BYSECOND held only the
	// leap second 60, which never occurs (RFC 5545 section 3.3.10).
	empty bool
}

// NewRRule construct a new RRule instance
func NewRRule(arg ROption) (*RRule, error) {
	if err := validateBounds(arg); err != nil {
		return nil, err
	}
	r := buildRRule(arg)
	return &r, nil
}

func buildRRule(arg ROption) RRule {
	r := RRule{}
	r.OrigOptions = arg
	// RFC 5545 section 3.3.10: with a DATE DTSTART, BYHOUR, BYMINUTE and
	// BYSECOND "MUST NOT be specified" and "MUST be ignored". They are left
	// out of evaluation only; OrigOptions and String() keep them.
	if parsed := arg.parsedStart(); parsed != nil && parsed.form == timeFormDate {
		arg.Byhour, arg.Byminute, arg.Bysecond = nil, nil, nil
	}
	// Time components expand into occurrence candidates, so repeated values
	// must not consume COUNT or shift a BYSETPOS selection.
	arg.Byhour = uniqueInts(arg.Byhour)
	arg.Byminute = uniqueInts(arg.Byminute)
	arg.Bysecond = uniqueInts(arg.Bysecond)
	// BYSECOND=60 is a valid leap second, but civil time here has none, so it
	// never occurs; time.Date would turn it into the next minute.
	if len(arg.Bysecond) > 0 {
		seconds := arg.Bysecond[:0:0]
		for _, s := range arg.Bysecond {
			if s != 60 {
				seconds = append(seconds, s)
			}
		}
		r.empty = len(seconds) == 0
		arg.Bysecond = seconds
	}
	// FREQ default to YEARLY
	r.freq = arg.Freq

	// INTERVAL default to 1
	if arg.Interval < 1 {
		arg.Interval = 1
	}
	r.interval = arg.Interval

	if arg.Count < 0 {
		arg.Count = 0
	}
	r.count = arg.Count

	// DTSTART default to now
	if arg.Dtstart.IsZero() {
		arg.Dtstart = time.Now().UTC()
	}
	arg.Dtstart = arg.Dtstart.Truncate(time.Second)
	r.dtstart = arg.Dtstart
	r.anchor = civilFromTime(r.dtstart)
	if parsed := arg.parsedStart(); parsed != nil {
		r.anchor = parsed.nominal
	}

	// UNTIL
	if arg.Until.IsZero() {
		// add largest representable duration (approximately 290 years).
		r.until = r.dtstart.Add(time.Duration(1<<63 - 1))
	} else {
		arg.Until = arg.Until.Truncate(time.Second)
		r.until = arg.Until
	}

	r.wkst = arg.Wkst.weekday
	r.bysetpos = arg.Bysetpos

	if len(arg.Byweekno) == 0 &&
		len(arg.Byyearday) == 0 &&
		len(arg.Bymonthday) == 0 &&
		len(arg.Byweekday) == 0 &&
		len(arg.Byeaster) == 0 {
		if r.freq == YEARLY {
			if len(arg.Bymonth) == 0 {
				arg.Bymonth = []int{int(r.anchor.month)}
			}
			arg.Bymonthday = []int{r.anchor.day}
		} else if r.freq == MONTHLY {
			arg.Bymonthday = []int{r.anchor.day}
		} else if r.freq == WEEKLY {
			arg.Byweekday = []Weekday{{weekday: toPyWeekday(r.anchor.utc().Weekday())}}
		}
	}
	r.bymonth = arg.Bymonth
	r.byyearday = arg.Byyearday
	r.byeaster = arg.Byeaster
	for _, mday := range arg.Bymonthday {
		if mday > 0 {
			r.bymonthday = append(r.bymonthday, mday)
		} else if mday < 0 {
			r.bynmonthday = append(r.bynmonthday, mday)
		}
	}
	r.byweekno = arg.Byweekno
	for _, wday := range arg.Byweekday {
		if wday.n == 0 || r.freq > MONTHLY {
			r.byweekday = append(r.byweekday, wday.weekday)
		} else {
			r.bynweekday = append(r.bynweekday, wday)
		}
	}
	if len(arg.Byhour) == 0 {
		if r.freq < HOURLY {
			r.byhour = []int{r.anchor.hour}
		}
	} else {
		r.byhour = arg.Byhour
	}
	if len(arg.Byminute) == 0 {
		if r.freq < MINUTELY {
			r.byminute = []int{r.anchor.minute}
		}
	} else {
		r.byminute = arg.Byminute
	}
	if len(arg.Bysecond) == 0 {
		if r.freq < SECONDLY {
			r.bysecond = []int{r.anchor.second}
		}
	} else {
		r.bysecond = arg.Bysecond
	}

	// Reset the timeset value
	r.timeset = nil

	if r.freq < HOURLY {
		r.timeset = make([]time.Time, 0, len(r.byhour)*len(r.byminute)*len(r.bysecond))
		for _, hour := range r.byhour {
			for _, minute := range r.byminute {
				for _, second := range r.bysecond {
					r.timeset = append(r.timeset, time.Date(1, 1, 1, hour, minute, second, 0, time.UTC))
				}
			}
		}
		sort.Sort(timeSlice(r.timeset))
	}

	r.Options = arg
	return r
}

func uniqueInts(values []int) []int {
	if len(values) < 2 {
		return values
	}
	seen := make(map[int]bool, len(values))
	unique := make([]int, 0, len(values))
	for _, value := range values {
		if !seen[value] {
			seen[value] = true
			unique = append(unique, value)
		}
	}
	return unique
}

// validateBounds checks the RRule's options are within the boundaries defined
// in RRFC 5545. This is useful to ensure that the RRule can even have any times,
// as going outside these bounds trivially will never have any dates. This can catch
// obvious user error.
func validateBounds(arg ROption) error {
	return validateRanges(arg, 60)
}

// validateRanges is validateBounds with the largest BYSECOND value as a
// parameter. NewRRule and the text parser both allow RFC 5545's leap second
// 60 since v1.12.0.
func validateRanges(arg ROption, maxSecond int) error {
	// The messages keep v1.10.0's text. BYSECOND reports "0 and 59" although
	// the leap second 60 is accepted, as earlier versions did.
	if err := checkRange(arg.Bysecond, "bysecond", 0, maxSecond, 59, false); err != nil {
		return err
	}
	if err := checkRange(arg.Byminute, "byminute", 0, 59, 59, false); err != nil {
		return err
	}
	if err := checkRange(arg.Byhour, "byhour", 0, 23, 23, false); err != nil {
		return err
	}
	if err := checkRange(arg.Bymonthday, "bymonthday", 1, 31, 31, true); err != nil {
		return err
	}
	if err := checkRange(arg.Byyearday, "byyearday", 1, 366, 366, true); err != nil {
		return err
	}
	if err := checkRange(arg.Byweekno, "byweekno", 1, 53, 53, true); err != nil {
		return err
	}
	if err := checkRange(arg.Bymonth, "bymonth", 1, 12, 12, false); err != nil {
		return err
	}
	if err := checkRange(arg.Bysetpos, "bysetpos", 1, 366, 366, true); err != nil {
		return err
	}

	// Days can optionally specify weeks, like BYDAY=+2MO for the 2nd Monday
	// of the month/year.
	for _, w := range arg.Byweekday {
		if w.n > 53 || w.n < -53 {
			return errors.New("byday must be between 1 and 53 or -1 and -53")
		}
	}

	if arg.Interval < 0 {
		return errors.New("interval must be greater than 0")
	}

	return nil
}

// checkRange reports the first value outside lo..hi (or -lo..-hi when
// plusMinus), naming lo..shownHi in the message.
func checkRange(values []int, param string, lo, hi, shownHi int, plusMinus bool) error {
	for _, v := range values {
		if (v >= lo && v <= hi) || (plusMinus && v <= -lo && v >= -hi) {
			continue
		}
		if plusMinus {
			return fmt.Errorf("%s must be between %d and %d or %d and %d", param, lo, shownHi, -lo, -shownHi)
		}
		return fmt.Errorf("%s must be between %d and %d", param, lo, shownHi)
	}
	return nil
}

type iterInfo struct {
	rrule *RRule
	// built reports whether the year tables exist. lastyear alone cannot say
	// so: it starts at 0, which is also a valid year (kentonium3/rrule-go#27).
	built       bool
	lastyear    int
	lastmonth   time.Month
	yearlen     int
	nextyearlen int
	firstyday   time.Time
	yearweekday int
	mmask       []int
	mrange      []int
	mdaymask    []int
	nmdaymask   []int
	wdaymask    []int
	wnomask     []int
	nwdaymask   []int
	eastermask  []int
}

func (info *iterInfo) rebuild(year int, month time.Month) {
	// Every mask is 7 days longer to handle cross-year weekly periods.
	if !info.built || year != info.lastyear {
		info.yearlen = 365 + isLeap(year)
		info.nextyearlen = 365 + isLeap(year+1)
		info.firstyday = time.Date(
			year, time.January, 1, 0, 0, 0, 0,
			info.rrule.dtstart.Location())
		info.yearweekday = toPyWeekday(info.firstyday.Weekday())
		info.wdaymask = WDAYMASK[info.yearweekday:]
		if info.yearlen == 365 {
			info.mmask = M365MASK
			info.mdaymask = MDAY365MASK
			info.nmdaymask = NMDAY365MASK
			info.mrange = M365RANGE
		} else {
			info.mmask = M366MASK
			info.mdaymask = MDAY366MASK
			info.nmdaymask = NMDAY366MASK
			info.mrange = M366RANGE
		}
		if len(info.rrule.byweekno) == 0 {
			info.wnomask = nil
		} else {
			info.wnomask = make([]int, info.yearlen+7)
			firstwkst := pymod(7-info.yearweekday+info.rrule.wkst, 7)
			no1wkst := firstwkst
			var wyearlen int
			if no1wkst >= 4 {
				no1wkst = 0
				// Number of days in the year, plus the days we got from last year.
				wyearlen = info.yearlen + pymod(info.yearweekday-info.rrule.wkst, 7)
			} else {
				// Number of days in the year, minus the days we left in last year.
				wyearlen = info.yearlen - no1wkst
			}
			div, mod := divmod(wyearlen, 7)
			numweeks := div + mod/4
			for _, n := range info.rrule.byweekno {
				if n < 0 {
					n += numweeks + 1
				}
				if !(0 < n && n <= numweeks) {
					continue
				}
				var i int
				if n > 1 {
					i = no1wkst + (n-1)*7
					if no1wkst != firstwkst {
						i -= 7 - firstwkst
					}
				} else {
					i = no1wkst
				}
				for j := 0; j < 7; j++ {
					info.wnomask[i] = 1
					i++
					if info.wdaymask[i] == info.rrule.wkst {
						break
					}
				}
			}
			if contains(info.rrule.byweekno, 1) {
				// Check week number 1 of next year as well
				// TODO: Check -numweeks for next year.
				i := no1wkst + numweeks*7
				if no1wkst != firstwkst {
					i -= 7 - firstwkst
				}
				if i < info.yearlen {
					// If week starts in next year, we
					// don't care about it.
					for j := 0; j < 7; j++ {
						info.wnomask[i] = 1
						i++
						if info.wdaymask[i] == info.rrule.wkst {
							break
						}
					}
				}
			}
			if no1wkst != 0 {
				// Check last week number of last year as
				// well. If no1wkst is 0, either the year
				// started on week start, or week number 1
				// got days from last year, so there are no
				// days from last year's last week number in
				// this year.
				var lnumweeks int
				if !contains(info.rrule.byweekno, -1) {
					lyearweekday := toPyWeekday(time.Date(
						year-1, 1, 1, 0, 0, 0, 0,
						info.rrule.dtstart.Location()).Weekday())
					lno1wkst := pymod(7-lyearweekday+info.rrule.wkst, 7)
					lyearlen := 365 + isLeap(year-1)
					if lno1wkst >= 4 {
						lno1wkst = 0
						lnumweeks = 52 + pymod(lyearlen+pymod(lyearweekday-info.rrule.wkst, 7), 7)/4
					} else {
						lnumweeks = 52 + pymod(info.yearlen-no1wkst, 7)/4
					}
				} else {
					lnumweeks = -1
				}
				if contains(info.rrule.byweekno, lnumweeks) {
					for i := 0; i < no1wkst; i++ {
						info.wnomask[i] = 1
					}
				}
			}
		}
	}
	if len(info.rrule.bynweekday) != 0 && (month != info.lastmonth || year != info.lastyear) {
		var ranges [][]int
		if info.rrule.freq == YEARLY {
			if len(info.rrule.bymonth) != 0 {
				for _, month := range info.rrule.bymonth {
					ranges = append(ranges, info.mrange[month-1:month+1])
				}
			} else {
				ranges = [][]int{{0, info.yearlen}}
			}
		} else if info.rrule.freq == MONTHLY {
			ranges = [][]int{info.mrange[month-1 : month+1]}
		}
		if len(ranges) != 0 {
			// Weekly frequency won't get here, so we may not
			// care about cross-year weekly periods.
			info.nwdaymask = make([]int, info.yearlen)
			for _, x := range ranges {
				first, last := x[0], x[1]
				last--
				for _, y := range info.rrule.bynweekday {
					wday, n := y.weekday, y.n
					var i int
					if n < 0 {
						i = last + (n+1)*7
						if i < first || i > last {
							continue
						}
						i -= pymod(info.wdaymask[i]-wday, 7)
					} else {
						i = first + (n-1)*7
						if i < first || i > last {
							continue
						}
						i += pymod(7-info.wdaymask[i]+wday, 7)
					}
					if first <= i && i <= last {
						info.nwdaymask[i] = 1
					}
				}
			}
		}
	}
	if len(info.rrule.byeaster) != 0 {
		info.eastermask = make([]int, info.yearlen+7)
		eyday := easter(year).YearDay() - 1
		for _, offset := range info.rrule.byeaster {
			// Check before adding: offset may be a machine-int extreme.
			if offset < -eyday || offset >= len(info.eastermask)-eyday {
				continue
			}
			info.eastermask[eyday+offset] = 1
		}
	}
	info.built = true
	info.lastyear = year
	info.lastmonth = month
}

func (info *iterInfo) calcDaySet(freq Frequency, year int, month time.Month, day int) (start, end int) {
	switch freq {
	case YEARLY:
		return 0, info.yearlen

	case MONTHLY:
		start, end = info.mrange[month-1], info.mrange[month]
		return start, end

	case WEEKLY:
		// We need to handle cross-year weeks here.
		i := time.Date(year, month, day, 0, 0, 0, 0, time.UTC).YearDay() - 1
		start, end = i, i+1
		for j := 0; j < 7; j++ {
			i++
			// if (not (0 <= i < self.yearlen) or
			//     self.wdaymask[i] == self.rrule._wkst):
			//  This will cross the year boundary, if necessary.
			if info.wdaymask[i] == info.rrule.wkst {
				break
			}

			end = i + 1
		}

		return start, end

	default:
		// DAILY, HOURLY, MINUTELY, SECONDLY:
		i := time.Date(year, month, day, 0, 0, 0, 0, time.UTC).YearDay() - 1
		return i, i + 1
	}
}

func (info *iterInfo) fillTimeSet(set *[]time.Time, freq Frequency, hour, minute, second int) {
	switch freq {
	case HOURLY:
		prepareTimeSet(set, len(info.rrule.byminute)*len(info.rrule.bysecond))
		for _, minute := range info.rrule.byminute {
			for _, second := range info.rrule.bysecond {
				*set = append(*set, time.Date(1, 1, 1, hour, minute, second, 0, time.UTC))
			}
		}
		sort.Sort(timeSlice(*set))
	case MINUTELY:
		prepareTimeSet(set, len(info.rrule.bysecond))
		for _, second := range info.rrule.bysecond {
			*set = append(*set, time.Date(1, 1, 1, hour, minute, second, 0, time.UTC))
		}
		sort.Sort(timeSlice(*set))
	case SECONDLY:
		prepareTimeSet(set, 1)
		*set = append(*set, time.Date(1, 1, 1, hour, minute, second, 0, time.UTC))
	default:
		prepareTimeSet(set, 0)
	}
}

func prepareTimeSet(set *[]time.Time, length int) {
	if len(*set) < length {
		*set = make([]time.Time, 0, length)
		return
	}

	*set = (*set)[:0]
}

// rIterator is a iterator of RRule
type rIterator struct {
	year     int
	month    time.Month
	day      int
	hour     int
	minute   int
	second   int
	weekday  int
	ii       iterInfo
	timeset  []time.Time
	total    int
	count    int
	remain   reusingRemainSlice
	finished bool
	dayset   []optInt
	last     time.Time
	// haveLast reports whether last holds an emitted occurrence; the zero
	// time, 0001-01-01T00:00:00Z, can itself be one (kentonium3/rrule-go#27).
	haveLast bool
	profile  civilDay
	// pending holds shifted gap instants, sorted and unique, until no
	// candidate generated later can precede them.
	pending     []time.Time
	peakPending int // observed by tests: pending stays within one gap window
	// window and later are reused gap-window buffers for rankSegments; the
	// segments built from them live only for one period.
	window, later []windowRank
	segments      []rankSegment
	// expanding reports that a period without BYSETPOS is prepared and its
	// expansion paused once an occurrence was ready; dayPos and clockPos name
	// the next candidate, and filtered keeps the day filter's result for the
	// sub-daily advance. One Next call therefore never buffers a whole period.
	expanding        bool
	dayPos, clockPos int
	filtered         bool
}

func (iterator *rIterator) generate() {
	if iterator.finished {
		return
	}

	for iterator.remain.Len() == 0 {
		if !iterator.expanding {
			if iterator.prepare() {
				return
			}
		}
		if iterator.expanding {
			if iterator.expand() || iterator.expanding {
				// Ended, or paused with an occurrence in remain.
				return
			}
		}
		if iterator.advance() {
			return
		}
	}
}

// prepare starts the period at the cursor: it builds and filters the day set,
// and either selects the BYSETPOS instants or arms the resumable expansion. It
// reports whether iteration ended.
func (iterator *rIterator) prepare() bool {
	r := iterator.ii.rrule
	{
		// UTC civil midnight bounds every candidate in this period. Other
		// locations retain the existing path: local midnight may normalize
		// backwards across a timezone transition.
		if r.dtstart.Location() == time.UTC {
			month, day := iterator.month, iterator.day
			if r.freq == YEARLY {
				month, day = time.January, 1
			} else if r.freq == MONTHLY {
				day = 1
			}
			periodStart := time.Date(iterator.year, month, day, 0, 0, 0, 0, time.UTC)
			if periodStart.After(r.until) {
				iterator.exhaust()
				return true
			}
		}
		// Get dayset with the right frequency
		setStart, setEnd := iterator.ii.calcDaySet(r.freq, iterator.year, iterator.month, iterator.day)
		iterator.fillDaySetMonotonic(setStart, setEnd)

		dayset := iterator.dayset
		filtered := false
		ordinalWeekdays := iterator.ii.nwdaymask
		hasByday := len(r.byweekday) != 0 || len(ordinalWeekdays) != 0

		// Do the "hard" work ;-)
		for dayIndex, day := range dayset {
			i := day.Int
			if len(r.bymonth) != 0 && !contains(r.bymonth, iterator.ii.mmask[i]) ||
				len(r.byweekno) != 0 && iterator.ii.wnomask[i] == 0 ||
				// Plain and ordinal values are alternatives in the same BYDAY list.
				hasByday && !contains(r.byweekday, iterator.ii.wdaymask[i]) &&
					(len(ordinalWeekdays) == 0 || ordinalWeekdays[i] == 0) ||
				len(r.byeaster) != 0 && iterator.ii.eastermask[i] == 0 ||
				(len(r.bymonthday) != 0 || len(r.bynmonthday) != 0) &&
					!contains(r.bymonthday, iterator.ii.mdaymask[i]) &&
					!contains(r.bynmonthday, iterator.ii.nmdaymask[i]) ||
				len(r.byyearday) != 0 &&
					(i < iterator.ii.yearlen &&
						!contains(r.byyearday, i+1) &&
						!contains(r.byyearday, -iterator.ii.yearlen+i) ||
						i >= iterator.ii.yearlen &&
							!contains(r.byyearday, i+1-iterator.ii.yearlen) &&
							!contains(r.byyearday, -iterator.ii.nextyearlen+i-iterator.ii.yearlen)) {
				dayset[dayIndex].Defined = false
				filtered = true
			}
		}

		iterator.filtered = filtered

		// BYSETPOS ranks the period's distinct instants, without expanding the
		// day-timeset Cartesian product. A day profile is reused for subdaily
		// periods.
		if len(r.bysetpos) != 0 && len(iterator.timeset) != 0 {
			segments, total, regular := iterator.rankSegments(dayset)
			var selected []selectedInstant
			for _, pos := range r.bysetpos {
				rank := pos - 1
				if pos < 0 {
					rank = total + pos
				}
				if rank < 0 || rank >= total {
					continue
				}
				if regular {
					d := segments[rank/len(iterator.timeset)]
					clock := nominalClock(iterator.timeset[rank%len(iterator.timeset)])
					res, shifted := r.civilCandidate(d.profile, clock)
					selected = appendSelected(selected, res, shifted)
					continue
				}
				for _, seg := range segments {
					if rank >= seg.count() {
						rank -= seg.count()
						continue
					}
					p, clock := seg.profile, 0
					if seg.window != nil {
						w := seg.window[rank]
						clock = int(w.clock)
						if w.onNext {
							p = seg.next
						}
					} else {
						clock = nominalClock(iterator.timeset[seg.lo+rank])
					}
					res, shifted := r.civilCandidate(p, clock)
					selected = appendSelected(selected, res, shifted)
					break
				}
			}
			sort.Slice(selected, func(i, j int) bool { return selected[i].t.Before(selected[j].t) })
			for _, c := range selected {
				if iterator.offer(c.t, c.shifted) {
					return true
				}
			}
		} else {
			iterator.expanding = true
			iterator.dayPos, iterator.clockPos = 0, 0
		}
	}
	return false
}

// expand offers the paused period's candidates, day by day and clock by clock
// in the order the whole-period loop used, and pauses as soon as remain holds
// an occurrence. offer, emit and release see the same calls in the same order
// as before; emit never reads remain, so interleaving Pop changes nothing. It
// reports whether iteration ended; expanding is cleared at the period's end.
func (iterator *rIterator) expand() bool {
	r := iterator.ii.rrule
	for ; iterator.dayPos < len(iterator.dayset); iterator.dayPos, iterator.clockPos = iterator.dayPos+1, 0 {
		day := iterator.dayset[iterator.dayPos]
		if !day.Defined || iterator.clockPos >= len(iterator.timeset) {
			continue
		}
		p := iterator.civilDay(day.Int)
		for iterator.clockPos < len(iterator.timeset) {
			clock := iterator.timeset[iterator.clockPos]
			iterator.clockPos++
			if iterator.offer(r.civilCandidate(p, nominalClock(clock))) {
				iterator.expanding = false
				return true
			}
			if iterator.remain.Len() != 0 {
				return false
			}
		}
	}
	iterator.expanding = false
	return false
}

// advance moves the cursor to the next period and releases the pending gap
// instants no later candidate can precede. It reports whether iteration ended.
func (iterator *rIterator) advance() bool {
	r := iterator.ii.rrule
	filtered := iterator.filtered
	{
		// Handle frequency and interval
		fixday := false
		if r.freq == YEARLY {
			if r.interval > MAXYEAR-iterator.year {
				iterator.exhaust()
				return true
			}
			iterator.year += r.interval
			iterator.ii.rebuild(iterator.year, iterator.month)
		} else if r.freq == MONTHLY {
			if r.interval > (MAXYEAR-iterator.year)*12+12-int(iterator.month) {
				iterator.exhaust()
				return true
			}
			months := int(iterator.month) - 1 + r.interval
			iterator.year += months / 12
			iterator.month = time.Month(months%12 + 1)
			iterator.ii.rebuild(iterator.year, iterator.month)
		} else if r.freq == WEEKLY {
			offset := pymod(iterator.weekday-r.wkst, 7)
			// Bound the interval before multiplying, retaining week alignment.
			if r.interval > (iterator.daysRemaining()+offset)/7 {
				iterator.exhaust()
				return true
			}
			iterator.day += r.interval*7 - offset
			iterator.weekday = r.wkst
			fixday = true
		} else if r.freq == DAILY {
			if r.interval > iterator.daysRemaining() {
				iterator.exhaust()
				return true
			}
			iterator.day += r.interval
			fixday = true
		} else if r.freq == HOURLY {
			if filtered {
				// Jump to one iteration before next day
				iterator.hour += ((23 - iterator.hour) / r.interval) * r.interval
			}
			// Clock residues repeat within one day's worth of interval steps.
			for attempts := 0; ; attempts++ {
				if attempts == 24 {
					iterator.exhaust()
					return true
				}
				hour, ok := iterator.advanceClock(r.interval, 24, iterator.hour)
				if !ok {
					iterator.exhaust()
					return true
				}
				iterator.hour = hour
				fixday = true
				if len(r.byhour) == 0 || contains(r.byhour, iterator.hour) {
					break
				}
			}
			iterator.ii.fillTimeSet(&iterator.timeset, r.freq, iterator.hour, iterator.minute, iterator.second)
		} else if r.freq == MINUTELY {
			if filtered {
				// Jump to one iteration before next day
				iterator.minute += ((1439 - (iterator.hour*60 + iterator.minute)) / r.interval) * r.interval
			}
			// Clock residues repeat within one day's worth of interval steps.
			for attempts := 0; ; attempts++ {
				if attempts == 1440 {
					iterator.exhaust()
					return true
				}
				minute, ok := iterator.advanceClock(r.interval, 1440, iterator.hour*60+iterator.minute)
				if !ok {
					iterator.exhaust()
					return true
				}
				iterator.hour, iterator.minute = minute/60, minute%60
				fixday = true
				if (len(r.byhour) == 0 || contains(r.byhour, iterator.hour)) &&
					(len(r.byminute) == 0 || contains(r.byminute, iterator.minute)) {
					break
				}
			}
			iterator.ii.fillTimeSet(&iterator.timeset, r.freq, iterator.hour, iterator.minute, iterator.second)
		} else if r.freq == SECONDLY {
			if filtered {
				// Jump to one iteration before next day
				iterator.second += (((86399 - (iterator.hour*3600 + iterator.minute*60 + iterator.second)) / r.interval) * r.interval)
			}
			// Clock residues repeat within one day's worth of interval steps.
			for attempts := 0; ; attempts++ {
				if attempts == 86400 {
					iterator.exhaust()
					return true
				}
				second, ok := iterator.advanceClock(r.interval, 86400, iterator.hour*3600+iterator.minute*60+iterator.second)
				if !ok {
					iterator.exhaust()
					return true
				}
				iterator.hour, iterator.minute, iterator.second = second/3600, second/60%60, second%60
				fixday = true
				if (len(r.byhour) == 0 || contains(r.byhour, iterator.hour)) &&
					(len(r.byminute) == 0 || contains(r.byminute, iterator.minute)) &&
					(len(r.bysecond) == 0 || contains(r.bysecond, iterator.second)) {
					break
				}
			}
			iterator.ii.fillTimeSet(&iterator.timeset, r.freq, iterator.hour, iterator.minute, iterator.second)
		}
		if fixday && iterator.day > 28 {
			daysinmonth := daysIn(iterator.month, iterator.year)
			if iterator.day > daysinmonth {
				for iterator.day > daysinmonth {
					iterator.day -= daysinmonth
					iterator.month++
					if iterator.month == 13 {
						iterator.month = 1
						iterator.year++
						if iterator.year > MAXYEAR {
							iterator.exhaust()
							return true
						}
					}
					daysinmonth = daysIn(iterator.month, iterator.year)
				}
				iterator.ii.rebuild(iterator.year, iterator.month)
			}
		}
		// The cursor now names the next period generated. Release every pending
		// instant that no candidate from it, or any later period, can precede.
		if len(iterator.pending) != 0 && iterator.release(iterator.frontier()) {
			return true
		}
	}
	return false
}

// frontier is a lower bound on any instant a later period can produce: the
// next period's unfiltered civil start, read as UTC, minus the largest offset
// in its day profile. Every later candidate is at or after that start, and the
// profile covers the offsets in force around it (see newCivilDay). Sub-daily
// starts are truncated, because BYMINUTE and BYSECOND can expand below the
// cursor's retained minute and second.
func (iterator *rIterator) frontier() time.Time {
	r := iterator.ii.rrule
	month, day, clock := iterator.month, iterator.day, 0
	switch r.freq {
	case YEARLY:
		month, day = time.January, 1
	case MONTHLY:
		day = 1
	case HOURLY:
		clock = iterator.hour * 3600
	case MINUTELY:
		clock = iterator.hour*3600 + iterator.minute*60
	case SECONDLY:
		clock = iterator.hour*3600 + iterator.minute*60 + iterator.second
	}
	p := newCivilDay(iterator.year, month, day, r.dtstart.Location())
	offset := p.before
	if p.after > offset {
		offset = p.after
	}
	return time.Unix(p.midnight+int64(clock)-int64(offset), 0)
}

// selectedInstant is a BYSETPOS choice; shifted ones go to the pending buffer.
type selectedInstant struct {
	t       time.Time
	shifted bool
}

// appendSelected keeps one entry per instant; a nominal entry wins, because
// the shifted duplicate adds nothing.
func appendSelected(selected []selectedInstant, t time.Time, shifted bool) []selectedInstant {
	for i := range selected {
		if selected[i].t.Equal(t) {
			selected[i].shifted = selected[i].shifted && shifted
			return selected
		}
	}
	return append(selected, selectedInstant{t, shifted})
}

// civilDay caches the profile for subdaily candidates without global state.
func (iterator *rIterator) civilDay(dayIndex int) civilDay {
	date := time.Date(iterator.year, 1, dayIndex+1, 0, 0, 0, 0, time.UTC)
	y, m, d := date.Date()
	if iterator.profile.year != y || iterator.profile.month != m || iterator.profile.day != d {
		iterator.profile = newCivilDay(y, m, d, iterator.ii.rrule.dtstart.Location())
	}
	return iterator.profile
}

// rankSegments builds a BYSETPOS period's rank space with duplicate instants
// removed before positions are counted (decision DM-01M97QFM33KZ2FC3GK7DQRRS7K).
// Days without a gap stay arithmetic, and regular reports that every segment
// is one whole day. On a gap day of length g, gap clock c resolves to the same
// instant as nominal clock c+g. Only the window [gapStart, gapEnd+g) can hold
// such pairs; it reaches into the next civil day for a late-evening gap or a
// skipped day, and is merged with that day when it is selected in this period.
func (iterator *rIterator) rankSegments(dayset []optInt) (segments []rankSegment, total int, regular bool) {
	timeset := iterator.timeset
	n := len(timeset)
	search := func(clock int) int {
		return sort.Search(n, func(i int) bool { return nominalClock(timeset[i]) >= clock })
	}
	add := func(s rankSegment) {
		if c := s.count(); c != 0 {
			segments = append(segments, s)
			total += c
		}
	}
	regular = true
	carryDay, carryLo := -1, 0
	iterator.window = iterator.window[:0]
	// One segment per selected day, plus two per gap day; reused per period.
	if cap(iterator.segments) < len(dayset)+4 {
		iterator.segments = make([]rankSegment, 0, len(dayset)+4)
	}
	segments = iterator.segments[:0]
	defer func() { iterator.segments = segments }()
	for k, day := range dayset {
		if !day.Defined {
			continue
		}
		p := iterator.civilDay(day.Int)
		start := 0
		if day.Int == carryDay {
			start = carryLo
		}
		lo, hi := n, n
		if p.gapStart < p.gapEnd {
			lo, hi = search(p.gapStart), search(p.gapEnd)
		}
		if lo == hi {
			regular = regular && start == 0
			add(rankSegment{profile: p, lo: start, hi: n})
			continue
		}
		regular = false
		gap := p.after - p.before
		end := p.gapEnd + gap
		add(rankSegment{profile: p, lo: start, hi: lo})
		wend := search(end)
		later := iterator.later[:0]
		if cap(later) < wend-hi {
			later = make([]windowRank, 0, wend-hi)
		}
		for i := hi; i < wend; i++ {
			c := nominalClock(timeset[i])
			later = append(later, windowRank{virtual: int32(c - gap), clock: int32(c)})
		}
		seg := rankSegment{profile: p}
		if end > 86400 {
			for _, next := range dayset[k+1:] {
				if !next.Defined {
					continue
				}
				if next.Int == day.Int+1 {
					seg.next = iterator.civilDay(next.Int)
					carryDay, carryLo = next.Int, search(end-86400)
					for i := 0; i < carryLo; i++ {
						c := nominalClock(timeset[i])
						later = append(later, windowRank{virtual: int32(c + 86400 - gap), clock: int32(c), onNext: true})
					}
				}
				break
			}
		}
		// Merge the gap clocks with the later nominal clocks; an equal virtual
		// clock is one instant, kept as its nominal clock. This period's gap
		// segments share the window buffer; each keeps a capacity-capped
		// subslice, so a later append cannot overwrite it.
		window := iterator.window
		if need := len(window) + (hi - lo) + len(later); cap(window) < need {
			grown := make([]windowRank, len(window), need)
			copy(grown, window)
			window = grown
		}
		first := len(window)
		i, j := lo, 0
		c := -1
		for i < hi || j < len(later) {
			if i < hi && c < 0 {
				c = nominalClock(timeset[i])
			}
			if j == len(later) || i < hi && int32(c) < later[j].virtual {
				window = append(window, windowRank{virtual: int32(c), clock: int32(c)})
				i, c = i+1, -1
				continue
			}
			if i < hi && int32(c) == later[j].virtual {
				i, c = i+1, -1
			}
			window = append(window, later[j])
			j++
		}
		iterator.later = later
		seg.window = window[first:len(window):len(window)]
		iterator.window = window
		add(seg)
		add(rankSegment{profile: p, lo: wend, hi: n})
	}
	return segments, total, regular
}

// emit counts only unique ascending instants, and applies DTSTART, UNTIL and
// COUNT. offer and release feed it in instant order, so a duplicate never
// consumes COUNT and no query path goes backwards.
func (iterator *rIterator) emit(res time.Time) bool {
	r := iterator.ii.rrule
	if res.Before(r.dtstart) || (iterator.haveLast && !res.After(iterator.last)) {
		return false
	}
	if res.After(r.until) {
		iterator.finish()
		return true
	}
	iterator.last, iterator.haveLast = res, true
	iterator.total++
	iterator.remain.Append(res)
	if iterator.count != 0 {
		iterator.count--
		if iterator.count == 0 {
			iterator.finish()
			return true
		}
	}
	return false
}

// offer passes a candidate to emit in instant order. A shifted gap instant is
// later than its nominal clock, so it waits in pending. A nominal instant first
// releases every earlier pending instant and absorbs an equal one (RFC 5545
// section 3.8.5.3: duplicate instances are ignored).
func (iterator *rIterator) offer(res time.Time, shifted bool) bool {
	if shifted {
		p := iterator.pending
		i := sort.Search(len(p), func(i int) bool { return !p[i].Before(res) })
		if i < len(p) && p[i].Equal(res) {
			return false
		}
		p = append(p, time.Time{})
		copy(p[i+1:], p[i:])
		p[i] = res
		iterator.pending = p
		if len(p) > iterator.peakPending {
			iterator.peakPending = len(p)
		}
		return false
	}
	if iterator.release(res) {
		return true
	}
	if len(iterator.pending) != 0 && iterator.pending[0].Equal(res) {
		iterator.pending = iterator.pending[1:]
	}
	return iterator.emit(res)
}

// release emits, in order, every pending instant before limit.
func (iterator *rIterator) release(limit time.Time) bool {
	for len(iterator.pending) != 0 && iterator.pending[0].Before(limit) {
		res := iterator.pending[0]
		iterator.pending = iterator.pending[1:]
		if iterator.emit(res) {
			return true
		}
	}
	return false
}

// finish ends iteration for good. emit calls it when COUNT or UNTIL is
// reached; every pending instant is later than the last emitted one, so none
// of them can be returned and they are discarded.
func (iterator *rIterator) finish() {
	iterator.pending = nil
	iterator.finished = true
}

// exhaust ends a calendar with no further periods. Pending instants are still
// valid occurrences, so they are drained in order first; emit may stop earlier
// at COUNT or UNTIL.
func (iterator *rIterator) exhaust() {
	for len(iterator.pending) != 0 {
		res := iterator.pending[0]
		iterator.pending = iterator.pending[1:]
		if iterator.emit(res) {
			return
		}
	}
	iterator.finish()
}

// daysRemaining includes any day carry not yet normalized by generate. Use
// UTC civil dates rather than local elapsed time, so DST does not alter steps.
// Unix seconds also avoid time.Duration's approximately 292-year limit.
func (iterator *rIterator) daysRemaining() int {
	end := time.Date(MAXYEAR+1, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
	monthStart := time.Date(iterator.year, iterator.month, 1, 0, 0, 0, 0, time.UTC).Unix()
	return int((end-monthStart)/86400) - iterator.day
}

// advanceClock bounds each inner BY-filter step before adding the interval.
// clock may exceed one day after the filtered-day shortcut. All arithmetic
// after the comparison is bounded by the supported civil calendar horizon,
// including on 32-bit systems; casting an unbounded interval alone is not safe.
func (iterator *rIterator) advanceClock(interval, unitsPerDay, clock int) (int, bool) {
	remaining := int64(iterator.daysRemaining())*int64(unitsPerDay) + int64(unitsPerDay-1-clock)
	if int64(interval) > remaining {
		return 0, false
	}
	total := int64(clock) + int64(interval)
	iterator.day += int(total / int64(unitsPerDay))
	return int(total % int64(unitsPerDay)), true
}

func (iterator *rIterator) fillDaySetMonotonic(start, end int) {
	desiredLen := end - start

	if cap(iterator.dayset) < desiredLen {
		iterator.dayset = make([]optInt, 0, desiredLen)
	} else {
		iterator.dayset = iterator.dayset[:0]
	}

	for i := start; i < end; i++ {
		iterator.dayset = append(iterator.dayset, optInt{
			Int:     i,
			Defined: true,
		})
	}
}

// next returns next occurrence and true if it exists, else zero value and false
func (iterator *rIterator) next() (time.Time, bool) {
	iterator.generate()
	return iterator.remain.Pop()
}

type reusingRemainSlice struct {
	storage []time.Time
	backup  []time.Time
}

func (s reusingRemainSlice) Len() int {
	return len(s.storage)
}

func (s *reusingRemainSlice) Append(t time.Time) {
	s.storage = append(s.storage, t)
	s.backup = s.storage
}

func (s *reusingRemainSlice) Pop() (ret time.Time, ok bool) {
	if len(s.storage) == 0 {
		return time.Time{}, false
	}

	ret, s.storage = s.storage[0], s.storage[1:]

	if len(s.storage) == 0 {
		// flush storage
		s.storage = s.backup[:0]
	}

	return ret, true
}

// Iterator return an iterator for RRule
func (r *RRule) Iterator() Next {
	if r.empty {
		return func() (time.Time, bool) { return time.Time{}, false }
	}
	return r.newIterator().next
}

func (r *RRule) newIterator() *rIterator {
	iterator := &rIterator{}
	iterator.year, iterator.month, iterator.day = r.anchor.year, r.anchor.month, r.anchor.day
	iterator.hour, iterator.minute, iterator.second = r.anchor.hour, r.anchor.minute, r.anchor.second
	iterator.weekday = toPyWeekday(r.anchor.utc().Weekday())

	iterator.ii = iterInfo{rrule: r}
	iterator.ii.rebuild(iterator.year, iterator.month)

	if r.freq < HOURLY {
		iterator.timeset = r.timeset
	} else {
		if r.freq >= HOURLY && len(r.byhour) != 0 && !contains(r.byhour, iterator.hour) ||
			r.freq >= MINUTELY && len(r.byminute) != 0 && !contains(r.byminute, iterator.minute) ||
			r.freq >= SECONDLY && len(r.bysecond) != 0 && !contains(r.bysecond, iterator.second) {
			iterator.timeset = nil
		} else {
			iterator.ii.fillTimeSet(&iterator.timeset, r.freq, iterator.hour, iterator.minute, iterator.second)
		}
	}
	iterator.count = r.count
	return iterator
}

// All returns all occurrences of the RRule.
// It is only supported second precision.
func (r *RRule) All() []time.Time {
	return all(r.Iterator())
}

// Between returns all the occurrences of the RRule between after and before.
// The inc keyword defines what happens if after and/or before are themselves occurrences.
// With inc == True, they will be included in the list, if they are found in the recurrence set.
// It is only supported second precision.
func (r *RRule) Between(after, before time.Time, inc bool) []time.Time {
	return between(r.Iterator(), after, before, inc)
}

// Before returns the last recurrence before the given datetime instance,
// or time.Time's zero value if no recurrence match.
// The inc keyword defines what happens if dt is an occurrence.
// With inc == True, if dt itself is an occurrence, it will be returned.
// It is only supported second precision.
func (r *RRule) Before(dt time.Time, inc bool) time.Time {
	return before(r.Iterator(), dt, inc)
}

// After returns the first recurrence after the given datetime instance,
// or time.Time's zero value if no recurrence match.
// The inc keyword defines what happens if dt is an occurrence.
// With inc == True, if dt itself is an occurrence, it will be returned.
// It is only supported second precision.
func (r *RRule) After(dt time.Time, inc bool) time.Time {
	return after(r.Iterator(), dt, inc)
}

// DTStart set a new DTSTART for the rule and recalculates the timeset if needed.
// It will be truncated to second precision.
// Default to `time.Now().UTC().Truncate(time.Second)`.
func (r *RRule) DTStart(dt time.Time) {
	r.dtStart(dt, nil)
}

// dtStart is the internal handoff for a shared parsed DTSTART. Public setters
// supply nil: their time value is authoritative, even if it equals a snapshot.
func (r *RRule) dtStart(dt time.Time, parsed *parsedTime) {
	r.OrigOptions.Dtstart = dt.Truncate(time.Second)
	r.OrigOptions.setParsedStart(parsed)
	*r = buildRRule(r.OrigOptions)
}

// GetDTStart gets DTSTART time for rrule
func (r *RRule) GetDTStart() time.Time {
	return r.dtstart
}

// Until set a new UNTIL for the rule and recalculates the timeset if needed.
// It will be truncated to second precision.
// Default to `Dtstart.Add(time.Duration(1<<63 - 1))`, approximately 290 years.
func (r *RRule) Until(ut time.Time) {
	r.OrigOptions.setParsedUntil(nil)
	r.OrigOptions.Until = ut.Truncate(time.Second)
	*r = buildRRule(r.OrigOptions)
}

// GetUntil gets UNTIL time for rrule
func (r *RRule) GetUntil() time.Time {
	return r.until
}
