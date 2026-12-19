# Supported boundaries and known limitations

These describe the maintained v1.13.0 implementation. They are not a promise of
complete iCalendar component support. The [changelog](../CHANGELOG.md) owns
release-specific corrections, and the [time-zone guide](timezones.md) explains
date/time behavior.

## Representation and compatibility

- Recurrence calculations use second precision; sub-second components are
  truncated. Go time has no leap second, so `BYSECOND=60`, which RFC 5545 allows,
  is accepted but never occurs: a rule whose only BYSECOND value is 60 has no
  occurrences. With a DATE DTSTART, BYSECOND is ignored altogether, 60 included.
- Calendar iteration is bounded by year 9999. When UNTIL is omitted, the effective
  default is DTSTART plus the largest Go `time.Duration`, approximately 290 years.
  Use an explicit DTSTART and an appropriate COUNT or UNTIL for predictable work.
- Years 0 to 9999 are supported. Go's zero time, 0001-01-01T00:00:00Z, means
  "not set" in `ROption.Until` and `ROption.Dtstart`, and in `Set.DTStart`. So
  `UNTIL=00010101T000000Z` is ignored and the default horizon above applies, and
  a set's DTSTART at that instant is treated as absent. An occurrence at that instant is
  returned normally. Use COUNT, or an UNTIL at another instant, instead.
- Negative years can only be built in code and are outside the supported range.
  BYEASTER uses the proleptic Gregorian Easter for them. On 32-bit platforms,
  iteration from a DTSTART far before year -5,000,000 can stop early, because the
  iterator counts days to year 9999 in an `int`.
- Go 1.16 remains supported. The fuzz-test file requires Go 1.18 or later.
- External positional `ROption` literals must use keyed fields in v1.9.0. See
  [migration](../MIGRATION.md) for this and the module-path change.

## Search cost and materialization

`All()` materializes the resulting slice. Large recurrence sets can therefore
use substantial memory. An iterator avoids accumulating the entire output, but
limiting emitted results alone does not bound the search for a never-matching
occurrence. To bound that search in time, use `IteratorContext` or
`BetweenContext` with a context that has a deadline or can be cancelled: the
context is checked during the search, not only between occurrences.

Unreachable sub-daily clock selections terminate. A rule that matches rarely or
never stops once no later occurrence can be at or before its UNTIL, in every time
zone; without UNTIL it stops at the default horizon described above. Do not treat
COUNT as a general CPU-cost limit. Applications handling untrusted rules should
retain their own validation and resource boundaries.

Since v1.14.0, `Between`, `After`, `AfterN` and `Contains`, on an `RRule` or a
`Set`, start generating occurrences shortly before the queried instant instead
of at DTSTART, so that work depends on the window asked for, not on how far it is
from DTSTART ([#41](https://github.com/kentonium3/rrule-go/issues/41)). Results
are unchanged. For a rule in a zone other than UTC, finding how far before the
query to start still takes one step per zone transition between DTSTART's year
and the query, up to a fixed cap. In these cases the search still starts at DTSTART, and its cost grows
with the distance from DTSTART, as in v1.13.0:

- a rule with COUNT;
- a rule whose DTSTART is not in `time.UTC`, in a program built with Go 1.18 or
  earlier;
- a `Set` with an RDATE at or after the queried instant whose location is not
  the rule's DTSTART location, compared as the same `*time.Location`, not by
  name. The parser usually loads each TZID separately, so this usually
  includes a parsed `RDATE;TZID=` value, even one that names the rule's own
  zone. UTC values, and zones a `Parser.Resolver` returns as one shared
  `*time.Location`, keep the fast path;
- a location whose lowest UTC offset around the query can't be found exactly:
  one with more than 16,384 offset changes between DTSTART's year and the
  query, or custom zone data with an offset change that Go reports
  ambiguously.

`Iterator`, `IteratorContext`, `All`, `Count`, `Before` and `BetweenContext`
always start at DTSTART.

## Sets and text parsing

`Set` has one effective RRULE, with RDATE additions and EXDATE exclusions.
Duplicate instants are removed and EXDATE wins over an inclusion. Multiple parsed
RRULE lines retain their historical last-wins behavior. EXRULE is ignored for
evaluation, although its date/time parts are checked during parsing. Do not use
it as an exclusion-rule implementation.

Rule conformance checks (RFC 5545 section 3.3.10) apply only to parsed text:

- `ROption` values built in code are not checked for forbidden combinations such
  as BYMONTHDAY with FREQ=WEEKLY. In a struct, zero means "not set", so
  `Interval: 0` and `Count: 0` cannot be told apart from forbidden input;
  `NewRRule` keeps its v1.10.0 behavior. `String()` on such a rule can produce
  text that default parsing rejects.
- EXRULE lines are parsed leniently, as before, because EXRULE is ignored for
  evaluation.

Text is read as RFC 5545 content lines (see [Calendar text](usage.md#calendar-text)),
but this package reads only the DTSTART, RRULE, EXRULE, RDATE and EXDATE
properties of one component. It does not read VTIMEZONE: a TZID must be a zone
`time.LoadLocation` can load, or one a `Parser.Resolver` maps. Other properties
are ignored, together with their folded continuation lines (lines that start
with a space or tab).

RDATE and EXDATE accept DATE and DATE-TIME values. A DATE value becomes midnight
in the applicable parsing location. Read without a TZID, it is written back as a
DATE, and as an EXDATE it excludes every occurrence on its date. An RDATE is
written as a DATE only when its midnight is midnight in the zone of the set's
DTSTART, because a DATE reads back in that zone; otherwise (a DTSTART given inside
the RRULE in another zone, or one changed with `DTStart`) it is written as a
date-time in its own zone, as in earlier versions. If that zone has no loadable
name, such as a fixed zone, the text does not parse back, as before. Read with a TZID
it is written back as a midnight date-time, as in earlier versions. Dates added
with `RDate`, `ExDate`, `SetRDates` or `SetExDates` are written as date-times.

Since v1.14.0, an RDATE in rule-set text (`Parser.RRuleSet`,
`Parser.RRuleSetFromLines`, `StrToRRuleSet` and the `StrSliceToRRuleSet`
functions) may also have `VALUE=PERIOD` values: a start date-time with an
explicit end or a duration. Only the period's start is an occurrence. The end is
checked to be after the start and is written back by `Set.String()`, but no
method returns it. A period whose start is changed in code, or that `SetRDates`
replaces, is written as a plain date-time. EXDATE, `StrToDates` and
`StrToDatesInLoc` still reject `VALUE=PERIOD`.

For a set read by a `Parser` or a `StrTo…` function, `Set.String()` text parses
back to the same occurrences and text when the set has a DTSTART, prints
non-empty text, and is parsed again with the same `Parser` (including its
`Resolver`) and the same default location, except for the DATE RDATE in a zone
without a loadable name described above, and for any RDATE or EXDATE value whose
location's written TZID does not load to the same rules, and for a DATE RDATE
with a TZID at a second midnight, described under
[Timezone data and unusual transitions](#timezone-data-and-unusual-transitions).
A fixed zone such as
`time.FixedZone("CustomEast", -18000)` is written as `TZID=CustomEast`, which does
not load, so the text does not parse back. `time.FixedZone("CET", 3600)` is
written as `TZID=CET`, which loads with summer time, so a floating July value
read at 09:00 in that default location (08:00 UTC) reads back at 07:00 UTC; for a
period this moves its start and its end alike. A set built in code can print text
that strict parsing rejects (see the conformance notes above). A set without a
DTSTART is anchored when it is built, so only its text is stable.

This package is a recurrence library, not a complete VCALENDAR event parser or
an application scheduling/notification service.

## Timezone data and unusual transitions

Named zones require usable timezone data in the Go deployment environment.
Occurrences are computed in the location of DTSTART. The library supports a
location whose UTC offset is constant, such as any `time.FixedZone`, or stays
within 24 hours of UTC and changes at most once in any 72 hours, as in every zone
of the IANA time zone database (checked against tzdata 2026f). For a location
that does neither, such as one built from custom TZif data, occurrences near its
offset changes can have the wrong offset, and a rule with UNTIL can stop before
an occurrence at or before UNTIL.

A DTSTART set in code at the second of two repeated local times, such as
`time.Date` gives for some zones, is written by `String()` as its local time with
its TZID, which RFC 5545 reads as the first of the two, earlier by the size of
the clock change. Local digits cannot name the second time, and writing DTSTART
in UTC would lose the zone the rule repeats in, so the earlier first instance is
the known limit. An RDATE or EXDATE date-time at such a time is written in UTC
and keeps its instant. In the few zones whose clocks have gone back at
midnight, such as Asia/Amman until 2022, this includes a DATE value with a TZID
that Go read as the second midnight: it is written as a UTC date-time on the
day before, so a DATE EXDATE for its local date no longer removes it after the
text is read back.
