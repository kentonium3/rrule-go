// Package rrule computes the occurrences of iCalendar recurrence rules (RFC
// 5545 RRULE, RDATE and EXDATE).
//
// RDATE and EXDATE values may be DATE or DATE-TIME values. Since v1.14.0, an
// RDATE in rule-set text may also list VALUE=PERIOD values; each period's start
// is an occurrence, and Set.String writes the period back.
//
// # Concurrency
//
// Iterating an RRule or Set (Iterator, All, Between, Before and After) does not
// modify it, so any number of goroutines may iterate the same value at once,
// provided no goroutine modifies it. A Set's RRule may also be iterated
// directly, or held by other sets, at the same time.
//
// The setters (Set.DTStart, Set.RRule, Set.RDate, Set.ExDate, Set.SetRDates,
// Set.SetExDates, RRule.DTStart and RRule.Until) are not synchronized.
// Set.DTStart and Set.RRule can also change the set's RRule, which other
// goroutines may be iterating directly. To modify a value that other goroutines
// iterate, guard it with a lock such as a sync.RWMutex: hold the write lock while
// calling a setter, and hold the read lock for a whole query, or for as long as
// an iterator is being consumed.
//
// An iterator reads its rule as it goes. After RRule.DTStart, RRule.Until or
// Set.DTStart (or Set.RRule, which can reset the given rule's DTSTART), an
// iterator of that rule or set that is still in use gives unspecified results,
// even in one goroutine; create a new iterator. A Set iterator copies the
// set's RDATE and EXDATE lists when it is created.
//
// A rule built with NewRRule from another rule's OrigOptions shares that rule's option
// slices: writing into an element of one changes the other's options and String(), and can
// change its occurrences. Use RRule.Clone or Set.Clone to derive an independent value.
//
// # Time zones
//
// Occurrences are computed in the location of DTSTART. The library supports a location
// whose UTC offset is constant, such as any time.FixedZone, or stays within 24 hours of
// UTC and changes at most once in any 72 hours, as in every zone of the IANA time zone
// database (checked against tzdata 2026f). For a location that does neither, such as
// one built from custom TZif data, occurrences near its offset changes can have the
// wrong offset, and a rule with UNTIL can stop before an occurrence at or before UNTIL.
//
// A DATE-TIME read in a zone at a local time that does not exist, in a
// daylight-saving gap, uses the UTC offset before the gap; a local time that
// occurs twice, in a fold, is its first occurrence (RFC 5545 section 3.3.5).
// This holds for DTSTART and, since v1.14.0, for RDATE and EXDATE values
// (including period starts and ends) and StrToDates values.
package rrule
