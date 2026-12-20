# Usage and examples

Install with the root [README](../README.md); upgrading users should first read
[MIGRATION.md](../MIGRATION.md). Use keyed `ROption` fields and an explicit DTSTART
for deterministic results. The package name is `rrule`.

## Choose an entry point

- `NewRRule` constructs a rule from Go options and validates numeric bounds.
  A missing DTSTART defaults to the current UTC time, and INTERVAL defaults to 1.
- `StrToRRule` parses text. A complete DTSTART plus RRULE retains its date/time
  form; a fragment without DTSTART has legacy serialization conventions. For
  a chosen evaluation location, use `StrToROptionInLocation` and then `NewRRule`.
- `StrToRRuleSet` parses a component with one effective RRULE, RDATE and EXDATE.
  See [set limitations](limitations.md#sets-and-text-parsing) before relying on
  multiple RRULE or EXRULE lines.

## Parse rule text

The `StrTo…` functions and the zero `rrule.Parser{}` parse strictly: they reject
rule text that RFC 5545 section 3.3.10 forbids, such as BYMONTHDAY with
FREQ=WEEKLY, COUNT=0 or a rule part written twice. The error says what to change
and wraps `rrule.ErrNonConformingRule`:

```go
_, err := rrule.StrToRRule("DTSTART:20270101T000000Z\nRRULE:FREQ=WEEKLY;BYMONTHDAY=5")
fmt.Println(err)
// BYMONTHDAY=5 cannot be used with FREQ=WEEKLY; choose another frequency, or use BYDAY to pick weekdays (RFC 5545 section 3.3.10)
fmt.Println(errors.Is(err, rrule.ErrNonConformingRule))
// true
```

`rrule.Parser{Lenient: true}` accepts every rule v1.10.0 accepted and evaluates it
as v1.10.0 did, apart from three RFC 5545 rules that v1.12.0 applies in both modes
(see [Calendar text](#calendar-text) and the [changelog](../CHANGELOG.md)). Use it
to load stored rules that were written before v1.11.0, and fall back to it only
when the strict error is `ErrNonConformingRule`:

```go
r, err := rrule.StrToRRule(stored)
if errors.Is(err, rrule.ErrNonConformingRule) {
	r, err = rrule.Parser{Lenient: true}.RRule(stored)
}
```

The lenient parse can still fail: the sentinel names only the first fault, and the
text may have another one. `Parser` has the methods `ROption`, `RRule`, `RRuleSet`
and `RRuleSetFromLines`, matching `StrToROptionInLocation`, `StrToRRule`,
`StrToRRuleSet` and `StrSliceToRRuleSetInLoc`. A `Parser` holds no state and is safe
for concurrent use if its `Resolver` is. `StrToROption` and `StrToROptionInLocation` also report value
range errors such as `bymonth must be between 1 and 12`, which do not wrap the
sentinel; see [MIGRATION.md](../MIGRATION.md#callers-of-the-options-functions-fall-back-on-any-error).

In a rule set, a failing RRULE line is reported as
`invalid RRULE line "<line>": <cause>`, wrapping the cause, so `errors.Is` works
through it.

## Calendar text

Since v1.12.0 the parse functions and `Parser` read rule text as RFC 5545 content
lines, in both modes, so text from a CalDAV client needs no cleaning first. They
accept CRLF, LF and bare-CR line endings, folded lines (a line break followed by
one space or tab), names and enumerated values in any ASCII case (since v1.12.1,
non-ASCII letters never fold to a keyword), quoted parameter
values, and DTSTART, RDATE and EXDATE parameters other than `TZID` and `VALUE`,
which are ignored:

```go
set, err := rrule.Parser{}.RRuleSet("DTSTART;TZID=\"America/New_York\":20260101T090000\r\n" +
	"rrule:freq=weekly;byday=mo,\r\n we;count=4\r\n")
fmt.Println(set.String())
// DTSTART;TZID=America/New_York:20260101T090000
// RRULE:FREQ=WEEKLY;COUNT=4;BYDAY=MO,WE
```

### Zone names Go cannot load

Clients may name a zone that `time.LoadLocation` does not know, such as the
Windows name `Eastern Standard Time`. When the text carries the VTIMEZONE that
defines the name, it is used (see [Calendar text and VTIMEZONE](#calendar-text-and-vtimezone)).
Otherwise parsing fails with `unknown time zone`. Give the `Parser` a `Resolver`
that maps such names to a location:

```go
windows := map[string]string{"Eastern Standard Time": "America/New_York"}
p := rrule.Parser{Resolver: rrule.TZIDResolverFunc(func(name string) (*time.Location, error) {
	if iana, ok := windows[name]; ok {
		return time.LoadLocation(iana)
	}
	return nil, fmt.Errorf("unknown Windows zone %q", name)
})}
set, err := p.RRuleSet("DTSTART;TZID=Eastern Standard Time:20260101T090000\nRRULE:FREQ=DAILY;COUNT=2")
fmt.Println(set.String())
// DTSTART;TZID=Eastern Standard Time:20260101T090000
// RRULE:FREQ=DAILY;COUNT=2
fmt.Println(set.All())
// [2026-01-01 09:00:00 -0500 EST 2026-01-02 09:00:00 -0500 EST]
```

The resolver is called only for names that `time.LoadLocation` cannot load.
`String()` writes the TZID as it was read, quoted if it contains `;`, `:` or `,`,
so the text parses back with the same resolver. If the resolver fails, the error
names the TZID and both causes:
`DTSTART: TZID "Pacific Standard Time": unknown time zone Pacific Standard Time; resolver: unknown Windows zone "Pacific Standard Time"`.
`ExampleParser_resolver` in the package documentation runs this example.

### DATE values

An RDATE or EXDATE written as a DATE, without a TZID, is written back as a DATE
(an RDATE only while its midnight is midnight in the zone of the set's DTSTART, in
which a DATE reads back; otherwise it is written as a date-time in its own zone):

```go
set, _ := rrule.StrToRRuleSet("DTSTART;VALUE=DATE:20260101\nRRULE:FREQ=DAILY;COUNT=3\nEXDATE;VALUE=DATE:20260102")
fmt.Println(set.String())
// DTSTART;VALUE=DATE:20260101
// RRULE:FREQ=DAILY;COUNT=3
// EXDATE;VALUE=DATE:20260102
```

When DTSTART has a time, a DATE EXDATE excludes every occurrence on that date, in
the occurrence's own time zone:

```go
set, _ := rrule.StrToRRuleSet("DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=3\nEXDATE;VALUE=DATE:20260102")
fmt.Println(set.All())
// [2026-01-01 09:00:00 +0000 UTC 2026-01-03 09:00:00 +0000 UTC]
```

With a DATE DTSTART, BYHOUR, BYMINUTE and BYSECOND have no effect (RFC 5545
section 3.3.10): `DTSTART;VALUE=DATE:20260101` with `RRULE:FREQ=DAILY;BYHOUR=9`
gives occurrences at midnight. With a DATE-TIME DTSTART, `BYSECOND=60`, a leap second, is
accepted and never occurs, because Go time has no second 60.

### Periods

Since v1.14.0 an RDATE in rule-set text may list periods (`VALUE=PERIOD`), each a
start date-time with an explicit end or a duration. The start is the occurrence,
and `String()` writes the period back:

```go
set, err := rrule.Parser{}.RRuleSet(`DTSTART:20260101T090000Z
RRULE:FREQ=WEEKLY;COUNT=2
RDATE;VALUE=PERIOD:20260110T090000Z/PT1H`)
if err != nil {
	log.Fatal(err)
}
fmt.Println(set.All())
// [2026-01-01 09:00:00 +0000 UTC 2026-01-08 09:00:00 +0000 UTC 2026-01-10 09:00:00 +0000 UTC]
fmt.Println(set.String())
// DTSTART:20260101T090000Z
// RRULE:FREQ=WEEKLY;COUNT=2
// RDATE;VALUE=PERIOD:20260110T090000Z/PT1H
```

A period whose end is not after its start, or whose duration is zero, negative or
malformed, is an error in both modes. EXDATE values cannot be periods.

## Calendar text and VTIMEZONE

Since v1.15.0 the parse functions and `Parser` read text by component, in both
modes, and use the VTIMEZONE definitions it carries
([#64](https://github.com/kentonium3/rrule-go/issues/64)).

### Which lines count

The rule or set comes from one component:

- bare property lines, outside any component;
- a VEVENT, VTODO or VJOURNAL, optionally inside a VCALENDAR;
- or a VCALENDAR whose own properties hold the rule lines.

Lines between `BEGIN:<name>` and its `END:<name>` belong to that component. Lines
of nested components, such as a VALARM, an `X-` component or a VTIMEZONE, are
never read as the rule's DTSTART, RRULE, EXRULE, RDATE or EXDATE. Other
properties of the event, such as UID or SUMMARY, are ignored by set parsing.
Text with no BEGIN or END line is read exactly as before.

The rule entry points (`StrToROption`, `StrToROptionInLocation`, `StrToRRule`,
`Parser.ROption` and `Parser.RRule`) keep their grammar inside the component:
one RRULE line, or a DTSTART line and an RRULE line. A VEVENT holding only those
lines parses; one that also has UID or SUMMARY is rejected, as the same lines
without the wrapper are. Pass a whole event to a set entry point
(`StrToRRuleSet`, `Parser.RRuleSet` and the slice variants).

### Zones the text defines

A VTIMEZONE in the text defines its TZID for every DTSTART, RDATE, EXDATE and
PERIOD value that names it, wherever it appears in the text, before or after the
lines that use it. In this example, the VTIMEZONE's own
DTSTART and RRULE play no part in the set; v1.14.0 read them as the set's:

```go
set, err := rrule.StrToRRuleSet(`BEGIN:VTIMEZONE
TZID:Foo
BEGIN:STANDARD
DTSTART:19701025T030000
RRULE:FREQ=YEARLY;BYMONTH=10;BYDAY=-1SU
TZOFFSETFROM:+0200
TZOFFSETTO:+0100
END:STANDARD
END:VTIMEZONE
DTSTART;TZID=Europe/Berlin:20250101T090000
RRULE:FREQ=DAILY;COUNT=2`)
fmt.Println(set.All())
// [2025-01-01 09:00:00 +0100 CET 2025-01-02 09:00:00 +0100 CET]
```

A definition takes precedence over a zone of the same name that
`time.LoadLocation` could load: a VTIMEZONE named `America/New_York` is used as
written (RFC 5545 section 3.2.19). Names the text does not define resolve as
before: `time.LoadLocation`, then `Parser.Resolver`.

Microsoft Outlook and Exchange export events with Windows zone names such as
`Eastern Standard Time`, which Go cannot load, together with the VTIMEZONE that
defines them. Every observance's DTSTART is written as `16010101T020000`, off
its rule's dates; the onsets are the rule's occurrences. Such an event parses
with no `Resolver`:

```go
set, err := rrule.StrToRRuleSet(`BEGIN:VCALENDAR
VERSION:2.0
BEGIN:VTIMEZONE
TZID:Eastern Standard Time
BEGIN:STANDARD
DTSTART:16010101T020000
TZOFFSETFROM:-0400
TZOFFSETTO:-0500
RRULE:FREQ=YEARLY;BYDAY=1SU;BYMONTH=11
END:STANDARD
BEGIN:DAYLIGHT
DTSTART:16010101T020000
TZOFFSETFROM:-0500
TZOFFSETTO:-0400
RRULE:FREQ=YEARLY;BYDAY=2SU;BYMONTH=3
END:DAYLIGHT
END:VTIMEZONE
BEGIN:VEVENT
UID:1@example.com
SUMMARY:Stand-up
DTSTART;TZID=Eastern Standard Time:20250307T090000
RRULE:FREQ=DAILY;COUNT=3
END:VEVENT
END:VCALENDAR`)
fmt.Println(set.All())
// [2025-03-07 09:00:00 -0500 -0500 2025-03-08 09:00:00 -0500 -0500 2025-03-09 09:00:00 -0400 -0400]
```

Each offset is named by the observance's first TZNAME, or numerically, as here,
when it has none.

### A zone stored apart from the rule text

`ParseVTimezone` reads one VTIMEZONE, optionally inside a VCALENDAR, and returns a
`*time.Location` named by its TZID. Supply it to rule text through
`Parser.Resolver`:

```go
loc, err := rrule.ParseVTimezone(storedVTimezone) // TZID:Eastern Standard Time
if err != nil {
	return err
}
p := rrule.Parser{Resolver: rrule.TZIDResolverFunc(func(name string) (*time.Location, error) {
	if name == loc.String() {
		return loc, nil
	}
	return nil, fmt.Errorf("unknown zone %q", name)
})}
set, err := p.RRuleSet("DTSTART;TZID=Eastern Standard Time:20250308T090000\nRRULE:FREQ=DAILY;COUNT=3")
// 2025-03-08 09:00 -05:00, 2025-03-09 09:00 -04:00, 2025-03-10 09:00 -04:00
```

`ExampleParseVTimezone` in the package documentation runs this example. Compile a
stored zone once and reuse the location: each call compiles the definition again
and returns a new location. `ParseVTimezone` is safe for concurrent use.

### Writing back

`String()` writes `TZID=<name>`, quoted when the name contains `;`, `:` or `,`,
never the VTIMEZONE. Keep the VTIMEZONE with the text, and supply it again when
you read the output back:

- **A name Go cannot load**, such as `Eastern Standard Time`: prepend the
  VTIMEZONE, or return the `ParseVTimezone` location from `Parser.Resolver`.
- **A definition that shadows an IANA name**, such as `TZID:America/New_York`:
  prepend the VTIMEZONE. Without it the name loads the IANA zone, and the
  `Resolver` is never asked.

A zone named `UTC` whose offset changes has a limit when used in code: a
DTSTART at a zero offset is written with `Z`; see
[limitations](limitations.md#calendar-components-and-vtimezone).

### Errors

These are errors in both default and Lenient mode, since v1.14.0 read such text
as a mix of components:

- a BEGIN with no END, an END with no BEGIN, or an END that does not match its
  BEGIN: `components: unbalanced: BEGIN:VEVENT at line 1 has no END`;
- more than one candidate component, such as two VEVENTs:
  `components: more than one candidate component: BEGIN:VEVENT at line 1 and BEGIN:VEVENT at line 4`;
- a VTIMEZONE inside an event, or two VTIMEZONEs with the same TZID;
- a VTIMEZONE that is invalid, over a limit or outside the supported zone
  profile, even when no value uses it. The error starts with
  `VTIMEZONE <tzid>:` (or `VTIMEZONE (line N):` when the error comes before
  its TZID is read) and names the property, the onsets or the limit at fault:
  `VTIMEZONE Bad: STANDARD at line 3: RRULE at line 7: FREQ=MONTHLY is not allowed; an observance rule must be FREQ=YEARLY`.

`ParseVTimezone` returns the same VTIMEZONE errors. The zone profile and the
limits are in [limitations](limitations.md#calendar-components-and-vtimezone).

## Handle errors

Handle construction and parsing errors. The inherited demonstrations below omit
some checks to keep the operations visible; application code should check them.
For a complete example with error handling, see the [timezone guide](timezones.md#an-explicit-parsed-gap-anchor-is-different).

## Choose a query

`Iterator()` returns a function yielding `(time.Time, bool)`; stop when the boolean
is false. `All()` materializes the full output. `Between(after, before, inc)`
selects a time range, while `Before` and `After` return a zero time if no occurrence
exists. The `inc` argument includes an occurrence exactly on a boundary. These
queries create iterators; they are not cached lookups. Read [search-cost limits](limitations.md#search-cost-and-materialization)
when evaluating large or user-supplied rules.

For DST, parsed anchors and serialization, use the [time-zone guide](timezones.md).
The [Go API reference](https://pkg.go.dev/github.com/kentonium3/rrule-go) includes
executable examples from `example_test.go`.

## Concurrency

Iterating an `RRule` or `Set` does not modify it (since v1.11.1; v1.11.0 and
earlier sorted a set's dates in place and wrote to the rule). Any number of
goroutines may call `Iterator`, `All`, `Between`, `Before` and `After` on the same
value at once, provided no goroutine modifies it. A `Set`'s `GetRDate`, `GetExDate`,
`Recurrence` and `String` keep the order in which the dates were added.

The setters are not synchronized: `Set.DTStart`, `Set.RRule`, `Set.RDate`,
`Set.ExDate`, `Set.SetRDates`, `Set.SetExDates`, `RRule.DTStart` and `RRule.Until`.
`Set.DTStart` and `Set.RRule` can also change the set's `RRule`. To modify a value
that other goroutines iterate, guard it with a lock. Hold the read lock for the
whole query, or for as long as an iterator is being consumed:

```go
var mu sync.RWMutex

go func() {
	mu.RLock()
	defer mu.RUnlock()
	_ = set.Between(from, to, true)
}()

go func() {
	mu.Lock()
	defer mu.Unlock()
	set.RDate(t)
}()
```

## Demonstrations


### rrule.RRule

```go
package main

import (
  "fmt"
  "time"

  "github.com/kentonium3/rrule-go"
)

func printTimeSlice(ts []time.Time) {
	for _, t := range ts {
		fmt.Println(t)
	}
}

func main() {
	// Daily, for 10 occurrences.
	r, _ := rrule.NewRRule(rrule.ROption{
		Freq:    rrule.DAILY,
		Count:   10,
		Dtstart: time.Date(1997, 9, 2, 9, 0, 0, 0, time.UTC),
	})

	fmt.Println(r.String())
	// DTSTART:19970902T090000Z
	// RRULE:FREQ=DAILY;COUNT=10

	printTimeSlice(r.All())
	// 1997-09-02 09:00:00 +0000 UTC
	// 1997-09-03 09:00:00 +0000 UTC
	// ...
	// 1997-09-07 09:00:00 +0000 UTC

	printTimeSlice(r.Between(
		time.Date(1997, 9, 6, 0, 0, 0, 0, time.UTC),
		time.Date(1997, 9, 8, 0, 0, 0, 0, time.UTC), true))
	// 1997-09-06 09:00:00 +0000 UTC
	// 1997-09-07 09:00:00 +0000 UTC

	// Every four years, the first Tuesday after a Monday in November, 3 occurrences (U.S. Presidential Election day).
	r, _ = rrule.NewRRule(rrule.ROption{
		Freq:       rrule.YEARLY,
		Interval:   4,
		Count:      3,
		Bymonth:    []int{11},
		Byweekday:  []rrule.Weekday{rrule.TU},
		Bymonthday: []int{2, 3, 4, 5, 6, 7, 8},
		Dtstart:    time.Date(1996, 11, 5, 9, 0, 0, 0, time.UTC),
	})

	fmt.Println(r.String())
	// DTSTART:19961105T090000Z
	// RRULE:FREQ=YEARLY;INTERVAL=4;COUNT=3;BYMONTH=11;BYMONTHDAY=2,3,4,5,6,7,8;BYDAY=TU

	printTimeSlice(r.All())
	// 1996-11-05 09:00:00 +0000 UTC
	// 2000-11-07 09:00:00 +0000 UTC
	// 2004-11-02 09:00:00 +0000 UTC
}

```

### rrule.Set

```go
func ExampleSet() {
	// Daily, for 7 occurrences.
	set := rrule.Set{}
	r, _ := rrule.NewRRule(rrule.ROption{
		Freq:    rrule.DAILY,
		Count:   7,
		Dtstart: time.Date(1997, 9, 2, 9, 0, 0, 0, time.UTC)})
	set.RRule(r)

	fmt.Println(set.String())
	// DTSTART:19970902T090000Z
	// RRULE:FREQ=DAILY;COUNT=7

	printTimeSlice(set.All())
	// 1997-09-02 09:00:00 +0000 UTC
	// 1997-09-03 09:00:00 +0000 UTC
	// 1997-09-04 09:00:00 +0000 UTC
	// 1997-09-05 09:00:00 +0000 UTC
	// 1997-09-06 09:00:00 +0000 UTC
	// 1997-09-07 09:00:00 +0000 UTC
	// 1997-09-08 09:00:00 +0000 UTC

	// Weekly, for 4 weeks, plus one time on day 7, and not on day 16.
	set = rrule.Set{}
	r, _ = rrule.NewRRule(rrule.ROption{
		Freq:    rrule.WEEKLY,
		Count:   4,
		Dtstart: time.Date(1997, 9, 2, 9, 0, 0, 0, time.UTC)})
	set.RRule(r)
	set.RDate(time.Date(1997, 9, 7, 9, 0, 0, 0, time.UTC))
	set.ExDate(time.Date(1997, 9, 16, 9, 0, 0, 0, time.UTC))

	fmt.Println(set.String())
	// DTSTART:19970902T090000Z
	// RRULE:FREQ=WEEKLY;COUNT=4
	// RDATE:19970907T090000Z
	// EXDATE:19970916T090000Z

	printTimeSlice(set.All())
	// 1997-09-02 09:00:00 +0000 UTC
	// 1997-09-07 09:00:00 +0000 UTC
	// 1997-09-09 09:00:00 +0000 UTC
	// 1997-09-23 09:00:00 +0000 UTC
}
```

### rrule.StrToRRule

```go
func ExampleStrToRRule() {
	// Compatible with old DTSTART
	r, _ := rrule.StrToRRule("FREQ=DAILY;DTSTART=20060101T150405Z;COUNT=5")
	fmt.Println(r.OrigOptions.RRuleString())
	// FREQ=DAILY;COUNT=5

	fmt.Println(r.OrigOptions.String())
	// DTSTART:20060101T150405Z
	// RRULE:FREQ=DAILY;COUNT=5

	fmt.Println(r.String())
	// DTSTART:20060101T150405Z
	// RRULE:FREQ=DAILY;COUNT=5

	printTimeSlice(r.All())
	// 2006-01-01 15:04:05 +0000 UTC
	// 2006-01-02 15:04:05 +0000 UTC
	// 2006-01-03 15:04:05 +0000 UTC
	// 2006-01-04 15:04:05 +0000 UTC
	// 2006-01-05 15:04:05 +0000 UTC
}
```

### rrule.StrToRRuleSet

```go
func ExampleStrToRRuleSet() {
	s, _ := rrule.StrToRRuleSet("DTSTART:20060101T150405Z\nRRULE:FREQ=DAILY;COUNT=5\nEXDATE:20060102T150405Z")
	fmt.Println(s.String())
	// DTSTART:20060101T150405Z
	// RRULE:FREQ=DAILY;COUNT=5
	// EXDATE:20060102T150405Z

	printTimeSlice(s.All())
	// 2006-01-01 15:04:05 +0000 UTC
	// 2006-01-03 15:04:05 +0000 UTC
	// 2006-01-04 15:04:05 +0000 UTC
	// 2006-01-05 15:04:05 +0000 UTC
}
```

For more examples see [python-dateutil](http://labix.org/python-dateutil/) documentation.
