// 2017-2022, Teambition. All rights reserved.

package rrule

import (
	"context"
	"fmt"
	"sort"
	"time"
)

// Set allows more complex recurrence setups, mixing multiple rules, dates, exclusion rules, and exclusion dates
type Set struct {
	dtstart     time.Time
	parsedStart *parsedTime
	rrule       *RRule
	rdate       []time.Time
	exdate      []time.Time
	// rdateParsed and exdateParsed hold how each parsed value was written,
	// for output and DATE matching. Each is nil or as long as its partner;
	// entries for values set in code are nil.
	rdateParsed  []*parsedTime
	exdateParsed []*parsedTime
}

// Recurrence returns a slice of all the recurrence rules for a set
func (set *Set) Recurrence() []string {
	var res []string

	if !set.dtstart.IsZero() {
		// No colon, DTSTART may have TZID, which would require a semicolon after DTSTART
		res = append(res, fmt.Sprintf("DTSTART%s", parsedStartString(set.dtstart, set.parsedStart)))
	}

	if set.rrule != nil {
		res = append(res, fmt.Sprintf("RRULE:%s", set.rrule.OrigOptions.RRuleString()))
	}

	for i, item := range set.rdate {
		res = append(res, "RDATE"+set.dateValueString(item, parsedAt(set.rdateParsed, i), false))
	}

	for i, item := range set.exdate {
		res = append(res, "EXDATE"+set.dateValueString(item, parsedAt(set.exdateParsed, i), true))
	}
	return res
}

func parsedAt(ps []*parsedTime, i int) *parsedTime {
	if i < len(ps) {
		return ps[i]
	}
	return nil
}

// dateValueString writes an RDATE or EXDATE value. A DATE value read without
// a TZID is written as DATE. A local time in a zone a TZIDResolver supplied,
// whether named on the value or inherited as a floating value from a resolved
// DTSTART, is written with the TZID as read, so the text parses back with the
// same resolver. Everything else, UTC values included, is written as earlier
// versions did. Metadata is used only while it still describes the stored
// time.
//
// A DATE value is read back in the zone of the DTSTART written before it. An
// EXDATE matches by civil date, so its zone does not matter. An RDATE keeps
// DATE only when midnight on its date in the DTSTART's zone is the same
// instant; otherwise (an inline DTSTART in another zone, or one set in code)
// it is written in its own zone as earlier versions did, which keeps its date
// for DATE EXDATE matching. As before, a zone without a loadable name (a fixed
// zone, say) does not read back from that form.
//
// An RDATE read as VALUE=PERIOD is written as a period (periodValueString).
func (set *Set) dateValueString(t time.Time, p *parsedTime, exdate bool) string {
	if p.valid(t) {
		switch {
		case p.form == timeFormDate && !p.hasTZID:
			if exdate || set.dtstart.IsZero() || set.readsBackAsDate(t, p) {
				return ";VALUE=DATE:" + p.nominal.utc().Format(DateFormat)
			}
		case p.period != nil && !exdate:
			return set.periodValueString(t, p)
		}
	}
	params, value := set.dateTimeValue(t, p)
	return params + ":" + value
}

// dateTimeValue returns the parameters (empty, or ";TZID=...") and the value
// of an RDATE or EXDATE written as a date-time. A local time in a zone a
// TZIDResolver supplied, named on the value or inherited by a floating value
// from a resolved DTSTART, is written as read with that TZID. Everything else
// is written in UTC with Z, or as local time with the location's name,
// quoted when it contains ';', ':' or ','. Metadata is used only while valid(t).
func (set *Set) dateTimeValue(t time.Time, p *parsedTime) (params, value string) {
	// A value whose local digits cannot name it (the second of two repeated
	// times) is written in UTC below.
	if p.valid(t) && p.form != timeFormUTC && p.nominal.readsBack(p.location, t) {
		tzid := p.tzid
		if p.form == timeFormFloating && set.parsedStart != nil && set.parsedStart.tzid != "" &&
			p.location == set.parsedStart.location {
			tzid = set.parsedStart.tzid
		}
		if tzid != "" {
			return ";TZID=" + tzidParam(tzid), p.nominal.utc().Format(LocalDateTimeFormat)
		}
	}
	if t.Location().String() != "UTC" && localReadsBack(t) {
		return ";TZID=" + tzidParam(t.Location().String()), t.Format(LocalDateTimeFormat)
	}
	return "", t.UTC().Format(DateTimeFormat)
}

// readsBackAsDate reports whether a DATE RDATE, written as DATE, reads back
// as the stored instant with the same civil date (which DATE EXDATEs match
// on): midnight on its date in the DTSTART's zone. A date skipped in either
// zone normalizes to another date and does not qualify.
func (set *Set) readsBackAsDate(t time.Time, p *parsedTime) bool {
	loc := set.dtstart.Location()
	if t.Location() == loc {
		return true
	}
	m := time.Date(p.nominal.year, p.nominal.month, p.nominal.day, 0, 0, 0, 0, loc)
	y, mo, d := m.Date()
	ty, tmo, td := t.Date()
	return m.Equal(t) && y == ty && mo == tmo && d == td
}

// affectsOutput reports whether an RDATE or EXDATE value's metadata can
// change what dateValueString writes or what isDateOnly reports: a DATE value
// without a TZID, a floating value (which may inherit a resolved DTSTART
// zone) or a value in a zone a TZIDResolver supplied. A UTC value or a value
// in a loaded zone is written the same without it. A value read as
// VALUE=PERIOD always keeps its metadata, which holds the period's end.
func (p *parsedTime) affectsOutput() bool {
	return p.form == timeFormDate && !p.hasTZID || p.form == timeFormFloating || p.tzid != "" ||
		p.period != nil
}

// isDateOnly reports a DATE value read without a TZID: as an EXDATE it
// excludes every occurrence on its civil date (RFC 5545 section 3.8.5.1).
func isDateOnly(t time.Time, p *parsedTime) bool {
	return p.valid(t) && p.form == timeFormDate && !p.hasTZID
}

type civilDate struct {
	year  int
	month time.Month
	day   int
}

// DTStart sets dtstart property for set.
// It will be truncated to second precision.
func (set *Set) DTStart(dtstart time.Time) {
	set.dtStart(dtstart, nil)
}

// dtStart transports an immutable parsed anchor internally. Public DTStart
// deliberately replaces its lexical/nominal semantics with the supplied time.
func (set *Set) dtStart(dtstart time.Time, parsed *parsedTime) {
	set.dtstart = dtstart.Truncate(time.Second)
	set.parsedStart = parsed
	if set.rrule != nil {
		set.rrule.dtStart(set.dtstart, parsed)
	}
}

// GetDTStart gets DTSTART for set
func (set *Set) GetDTStart() time.Time {
	return set.dtstart
}

// RRule set the RRULE for set.
// There is the only one RRULE in the set as https://tools.ietf.org/html/rfc5545#appendix-A.1
func (set *Set) RRule(rrule *RRule) {
	if !rrule.OrigOptions.Dtstart.IsZero() {
		set.dtstart = rrule.dtstart
		set.parsedStart = rrule.OrigOptions.parsedStart()
	} else if !set.dtstart.IsZero() {
		rrule.dtStart(set.dtstart, set.parsedStart)
	}
	set.rrule = rrule
}

// GetRRule returns the rrules in the set
func (set *Set) GetRRule() *RRule {
	return set.rrule
}

// RDate include the given datetime instance in the recurrence set generation.
// It will be truncated to second precision.
func (set *Set) RDate(rdate time.Time) {
	set.rDate(rdate, nil)
}

// rDate adds an RDATE with how it was written.
func (set *Set) rDate(rdate time.Time, p *parsedTime) {
	if p != nil && set.rdateParsed == nil {
		set.rdateParsed = make([]*parsedTime, len(set.rdate), len(set.rdate)+1)
	}
	set.rdate = append(set.rdate, rdate.Truncate(time.Second))
	if set.rdateParsed != nil {
		set.rdateParsed = append(set.rdateParsed, p)
	}
}

// SetRDates sets explicitly added dates (rdates) in the set.
// It will be truncated to second precision.
func (set *Set) SetRDates(rdates []time.Time) {
	set.rdateParsed = nil
	set.rdate = make([]time.Time, 0, len(rdates))
	for _, rdate := range rdates {
		set.rdate = append(set.rdate, rdate.Truncate(time.Second))
	}
}

// GetRDate returns explicitly added dates (rdates) in the set
func (set *Set) GetRDate() []time.Time {
	return set.rdate
}

// ExDate include the given datetime instance in the recurrence set exclusion list.
// Dates included that way will not be generated,
// even if some inclusive rrule or rdate matches them.
// It will be truncated to second precision.
func (set *Set) ExDate(exdate time.Time) {
	set.exDate(exdate, nil)
}

// exDate adds an EXDATE with how it was written.
func (set *Set) exDate(exdate time.Time, p *parsedTime) {
	if p != nil && set.exdateParsed == nil {
		set.exdateParsed = make([]*parsedTime, len(set.exdate), len(set.exdate)+1)
	}
	set.exdate = append(set.exdate, exdate.Truncate(time.Second))
	if set.exdateParsed != nil {
		set.exdateParsed = append(set.exdateParsed, p)
	}
}

// SetExDates sets explicitly excluded dates (exdates) in the set.
// It will be truncated to second precision.
func (set *Set) SetExDates(exdates []time.Time) {
	set.exdateParsed = nil
	set.exdate = make([]time.Time, 0, len(exdates))
	for _, exdate := range exdates {
		set.exdate = append(set.exdate, exdate.Truncate(time.Second))
	}
}

// GetExDate returns explicitly excluded dates (exdates) in the set
func (set *Set) GetExDate() []time.Time {
	return set.exdate
}

type genItem struct {
	dt  time.Time
	gen Next
}

type genItemSlice []genItem

func (s genItemSlice) Len() int           { return len(s) }
func (s genItemSlice) Swap(i, j int)      { s[i], s[j] = s[j], s[i] }
func (s genItemSlice) Less(i, j int) bool { return s[i].dt.Before(s[j].dt) }

func addGenList(genList *[]genItem, next Next) {
	dt, ok := next()
	if ok {
		*genList = append(*genList, genItem{dt, next})
	}
}

// Iterator returns an iterator for rrule.Set
func (set *Set) Iterator() (next func() (time.Time, bool)) {
	return set.iterator(nil)
}

// IteratorContext returns an iterator over the set's occurrences that stops when ctx is done, as
// RRule.IteratorContext does. The check also covers the work of skipping EXDATE matches and of
// finding the rule's first occurrence. Sorting the set's RDATE and EXDATE lists when the iterator is
// built is not interrupted.
func (set *Set) IteratorContext(ctx context.Context) (next Next, err func() error) {
	if ctx == nil {
		panic("rrule: nil Context")
	}
	if ctx.Done() == nil {
		return set.Iterator(), nilErr
	}
	sig := newStopSignal(ctx)
	if sig.poll("start", true) {
		return emptyNext, sig.errValue
	}
	return set.iterator(sig), sig.errValue
}

// iterator merges the RRULE and RDATEs and removes EXDATEs. With a stop
// signal it charges each merge turn and EXDATE step, shares the signal with
// the rule's iterator and checks it before returning a value; with nil, each
// of those is one nil check.
func (set *Set) iterator(sig *stopSignal) Next {
	return set.iteratorAt(sig, nil)
}

// iteratorAt is iterator, except that when near is not nil (and sig is nil)
// the rule's iterator may start near *near instead of at DTSTART
// (kentonium3/rrule-go#41). Its values at or after *near are then exactly
// iterator's; values before it may be missing. Only the rule's iterator
// differs: the RDATE and EXDATE lists, the merge, de-duplication and EXDATE
// steps are the same.
//
// Invariant 5 (the first four are on rIterator): Set ties follow S1. When an
// RDATE and a rule occurrence are the same instant, the merge returns the one
// whose source it took a value from last, which depends on values before
// *near. The two can differ only in Location(). So the rule is positioned
// only when it is eligible at *near and S1 holds: no RDATE at or after *near
// has a Location() other than the rule's DTSTART location (pointer
// comparison; see nearRDatesShareLocation). Every tie at or after *near is
// then between equal values, and the merge order can't change a returned
// value or a DATE EXDATE outcome. Otherwise the rule walks from DTSTART.
func (set *Set) iteratorAt(sig *stopSignal, near *time.Time) Next {
	rlist := []genItem{}
	exlist := []genItem{}

	// Sort copies: iteration must not write to the set, so concurrent
	// iteration is safe and the getters keep the caller's order (#28).
	rdate := append([]time.Time(nil), set.rdate...)
	sort.Sort(timeSlice(rdate))

	// DATE EXDATEs read without a TZID match by civil date; the others match
	// exact instants, as before.
	var exdate []time.Time
	var exDays map[civilDate]bool
	if set.exdateParsed == nil {
		exdate = append(exdate, set.exdate...)
	} else {
		for i, t := range set.exdate {
			if p := set.exdateParsed[i]; isDateOnly(t, p) {
				if exDays == nil {
					exDays = map[civilDate]bool{}
				}
				exDays[civilDate{p.nominal.year, p.nominal.month, p.nominal.day}] = true
			} else {
				exdate = append(exdate, t)
			}
		}
	}
	sort.Sort(timeSlice(exdate))
	// The preprocessing above is linear or n log n in the caller's lists and
	// is not interrupted; finding the rule's first occurrence is.
	if sig != nil && sig.poll("setup", true) {
		return emptyNext
	}

	addGenList(&rlist, timeSliceIterator(rdate))
	if set.rrule != nil {
		if sig == nil {
			addGenList(&rlist, set.ruleIteratorNear(rdate, near))
		} else {
			addGenList(&rlist, set.rrule.nestedIterator(sig))
			if sig.stopped {
				return emptyNext
			}
		}
	}
	sort.Sort(genItemSlice(rlist))
	addGenList(&exlist, timeSliceIterator(exdate))
	sort.Sort(genItemSlice(exlist))

	// last.ok, not last.dt.IsZero(), says whether an occurrence was returned:
	// Go's zero time, 0001-01-01T00:00:00Z, is itself a possible occurrence.
	// They share one variable, so the closure stays in its size class with sig.
	var last struct {
		dt time.Time
		ok bool
	}
	return func() (time.Time, bool) {
		for len(rlist) != 0 {
			if sig != nil && sig.charge(1, "merge") {
				rlist, exlist = nil, nil // drop every buffered candidate
				return time.Time{}, false
			}
			dt := rlist[0].dt
			var ok bool
			rlist[0].dt, ok = rlist[0].gen()
			if !ok {
				// A child's false is exhaustion only if no stop was seen:
				// a stopped rule iterator also returns false.
				if sig != nil && sig.stopped {
					rlist, exlist = nil, nil // drop every buffered candidate
					return time.Time{}, false
				}
				rlist = rlist[1:]
			}
			sort.Sort(genItemSlice(rlist))
			if !last.ok || !last.dt.Equal(dt) {
				// A DATE EXDATE excludes this representation of the instant
				// only; an equal instant from another source, whose civil
				// date is allowed, still gets its own check.
				if exDays != nil {
					y, m, d := dt.Date()
					if exDays[civilDate{y, m, d}] {
						continue
					}
				}
				for len(exlist) != 0 && exlist[0].dt.Before(dt) {
					if sig != nil && sig.charge(1, "exdate") {
						rlist, exlist = nil, nil // drop every buffered candidate
						return time.Time{}, false
					}
					exlist[0].dt, ok = exlist[0].gen()
					if !ok {
						exlist = exlist[1:]
					}
					sort.Sort(genItemSlice(exlist))
				}
				last.dt, last.ok = dt, true
				if len(exlist) == 0 || !dt.Equal(exlist[0].dt) {
					if sig != nil && sig.deliver() {
						rlist, exlist = nil, nil // drop every buffered candidate
						return time.Time{}, false
					}
					return dt, true
				}
			}
		}
		return time.Time{}, false
	}
}

// ruleIteratorNear returns the rule's iterator for iteratorAt: positioned at
// *near when the rule is eligible there and S1 holds, and from DTSTART
// otherwise. rdate is the set's sorted RDATE copy.
func (set *Set) ruleIteratorNear(rdate []time.Time, near *time.Time) Next {
	r := set.rrule
	if near == nil {
		return r.Iterator()
	}
	if r.empty {
		return emptyNext
	}
	// S1 first: it is a scan that builds no iterator, and when it fails the
	// rule starts at DTSTART without building a positioned iterator first.
	// Otherwise eligibility (E1 to E6, in position) decides.
	iterator := &rIterator{}
	positioned := false
	if nearRDatesShareLocation(rdate, *near, r.dtstart.Location()) {
		positioned = r.initIteratorAt(iterator, near)
	} else {
		r.initIterator(iterator)
	}
	if nearHooks.observe != nil {
		nearHooks.observe(positioned)
	}
	return iterator.next
}

// nearRDatesShareLocation reports condition S1: every RDATE at or after x in
// the sorted list rdate has Location() loc, compared by pointer. The parser
// usually loads each TZID separately, so a parsed RDATE;TZID= usually fails
// S1 even when it names the rule's zone; UTC values, and zones a
// Parser.Resolver returns as one shared *time.Location, pass.
func nearRDatesShareLocation(rdate []time.Time, x time.Time, loc *time.Location) bool {
	for i := sort.Search(len(rdate), func(i int) bool { return !rdate[i].Before(x) }); i < len(rdate); i++ {
		if rdate[i].Location() != loc {
			return false
		}
	}
	return true
}

// All returns all occurrences of the rrule.Set.
// It is only supported second precision.
func (set *Set) All() []time.Time {
	return all(set.Iterator())
}

// Between returns all the occurrences of the rrule between after and before.
// The inc keyword defines what happens if after and/or before are themselves occurrences.
// With inc == True, they will be included in the list, if they are found in the recurrence set.
// It is only supported second precision.
func (set *Set) Between(after, before time.Time, inc bool) []time.Time {
	return between(set.iteratorAt(nil, &after), after, before, inc)
}

// Before Returns the last recurrence before the given datetime instance,
// or time.Time's zero value if no recurrence match.
// The inc keyword defines what happens if dt is an occurrence.
// With inc == True, if dt itself is an occurrence, it will be returned.
// It is only supported second precision.
func (set *Set) Before(dt time.Time, inc bool) time.Time {
	return before(set.Iterator(), dt, inc)
}

// After returns the first recurrence after the given datetime instance,
// or time.Time's zero value if no recurrence match.
// The inc keyword defines what happens if dt is an occurrence.
// With inc == True, if dt itself is an occurrence, it will be returned.
// It is only supported second precision.
func (set *Set) After(dt time.Time, inc bool) time.Time {
	return after(set.iteratorAt(nil, &dt), dt, inc)
}

// AfterN returns up to n occurrences of the set after dt, as RRule.AfterN does.
func (set *Set) AfterN(dt time.Time, n int, inc bool) []time.Time {
	if n <= 0 {
		return []time.Time{}
	}
	return afterN(set.iteratorAt(nil, &dt), dt, n, inc)
}

// Count returns the number of occurrences of the set, as All returns them: RDATEs added,
// EXDATEs removed and each instant once (RFC 5545 section 3.8.5.3). A set whose RRULE has
// no COUNT or UNTIL returns 0 and ErrUnbounded at once; a set with no RRULE is finite.
// Like RRule.Count, it walks every occurrence, and returns an error if the count overflows
// an int; to count under a deadline, count the values of IteratorContext.
func (set *Set) Count() (int, error) {
	if set.rrule != nil && !set.rrule.bounded() {
		return 0, ErrUnbounded
	}
	return countOccurrences(set.Iterator())
}

// Contains reports whether dt is an occurrence of the set, as All returns them: an RRULE
// occurrence or an RDATE that no EXDATE removes. A DATE EXDATE removes an occurrence whose
// date, in the location it is given in, is that date.
func (set *Set) Contains(dt time.Time) bool {
	return isOccurrence(set.iteratorAt(nil, &dt), dt)
}
