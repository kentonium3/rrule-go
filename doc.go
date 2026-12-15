// Package rrule computes the occurrences of iCalendar recurrence rules (RFC
// 5545 RRULE, RDATE and EXDATE).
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
package rrule
