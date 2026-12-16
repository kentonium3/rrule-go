package rrule

import "time"

// The copy helpers keep nil as nil and an empty non-nil slice as empty
// non-nil. A copy's capacity equals its length, so append on either side
// allocates instead of writing into storage the other still uses.

func copyInts(s []int) []int {
	if s == nil {
		return nil
	}
	c := make([]int, len(s))
	copy(c, s)
	return c
}

func copyWeekdays(s []Weekday) []Weekday {
	if s == nil {
		return nil
	}
	c := make([]Weekday, len(s))
	copy(c, s)
	return c
}

func copyTimes(s []time.Time) []time.Time {
	if s == nil {
		return nil
	}
	c := make([]time.Time, len(s))
	copy(c, s)
	return c
}

// copyParsed copies the list; the records it points to are shared, because a
// parse record is never changed after parsing.
func copyParsed(s []*parsedTime) []*parsedTime {
	if s == nil {
		return nil
	}
	c := make([]*parsedTime, len(s))
	copy(c, s)
	return c
}

// cloneOptions copies o with new storage for each slice, one slice per line.
// The parse record is shared: it is never changed after parsing, and setters
// replace the pointer instead of writing through it.
func cloneOptions(o ROption) ROption {
	c := o
	c.Bysetpos = copyInts(o.Bysetpos)
	c.Bymonth = copyInts(o.Bymonth)
	c.Bymonthday = copyInts(o.Bymonthday)
	c.Byyearday = copyInts(o.Byyearday)
	c.Byweekno = copyInts(o.Byweekno)
	c.Byweekday = copyWeekdays(o.Byweekday)
	c.Byhour = copyInts(o.Byhour)
	c.Byminute = copyInts(o.Byminute)
	c.Bysecond = copyInts(o.Bysecond)
	c.Byeaster = copyInts(o.Byeaster)
	return c
}

// Clone returns an independent copy of r. The copy has the same occurrences and String()
// output as r, including how DTSTART and UNTIL were written when r was parsed (floating,
// DATE or TZID); a setter that replaces a value drops its written form, as on r.
//
// Clone shares no mutable state with r. Setters on either, writes into the slices of
// either's OrigOptions or Options, and adding either to a Set leave the other unchanged.
// Clone reads r like an iterator does, so it may run while r is being iterated, but not
// while r is being changed (a setter, or a write into its option slices).
//
// Clone is the safe way to derive a rule from r. A rule built with NewRRule(r.OrigOptions)
// shares r's option slices, so writing into one changes the other. To revise options other
// than DTSTART and UNTIL, edit a clone's OrigOptions and pass them to NewRRule:
//
//	opt := r.Clone().OrigOptions
//	opt.Freq = rrule.WEEKLY
//	weekly, err := rrule.NewRRule(opt)
//
// NewRRule keeps the written form of DTSTART and UNTIL while their values and locations
// are unchanged. If r was built without a DTSTART, set opt.Dtstart = r.GetDTStart() first,
// or NewRRule starts the new rule at the current time.
//
// Clone of a nil *RRule returns nil.
func (r *RRule) Clone() *RRule {
	if r == nil {
		return nil
	}
	c := *r
	c.OrigOptions = cloneOptions(r.OrigOptions)
	c.Options = cloneOptions(r.Options)
	c.bysetpos = copyInts(r.bysetpos)
	c.bymonth = copyInts(r.bymonth)
	c.bymonthday = copyInts(r.bymonthday)
	c.bynmonthday = copyInts(r.bynmonthday)
	c.byyearday = copyInts(r.byyearday)
	c.byweekno = copyInts(r.byweekno)
	c.byweekday = copyInts(r.byweekday)
	c.bynweekday = copyWeekdays(r.bynweekday)
	c.byhour = copyInts(r.byhour)
	c.byminute = copyInts(r.byminute)
	c.bysecond = copyInts(r.bysecond)
	c.byeaster = copyInts(r.byeaster)
	c.timeset = copyTimes(r.timeset)
	return &c
}

// Clone returns an independent copy of set: its DTSTART, a clone of its RRULE (see
// RRule.Clone), and copies of its RDATE and EXDATE lists, keeping how each value was
// written when the set was parsed. The copy has the same occurrences and String() output
// as set. Changing the copy never changes set, set's RRULE or other sets holding that
// RRULE, and changing set never changes the copy or the copy's RRULE. Like RRule.Clone,
// it may run while set is being iterated, but not while set is being changed.
// Clone of a nil *Set returns nil.
func (set *Set) Clone() *Set {
	if set == nil {
		return nil
	}
	return &Set{
		dtstart:      set.dtstart,
		parsedStart:  set.parsedStart,
		rrule:        set.rrule.Clone(),
		rdate:        copyTimes(set.rdate),
		exdate:       copyTimes(set.exdate),
		rdateParsed:  copyParsed(set.rdateParsed),
		exdateParsed: copyParsed(set.exdateParsed),
	}
}
