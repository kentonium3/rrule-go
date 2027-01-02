# Supported boundaries and known limitations

These describe the maintained v1.15.1 implementation. They are not a promise of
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
- `NewRRule` validates its options, but `RRule.DTStart`, `RRule.Until`,
  `Set.DTStart` and `Set.RRule` rebuild a rule from its `OrigOptions` without
  checking them again. Editing a built rule's `OrigOptions`, or using a zero-value
  `RRule` built without `NewRRule`, can give a rule that never ends. To change a
  rule, edit a `Clone`'s options and pass them to `NewRRule`. If those options'
  `Dtstart` is zero, set it to `r.GetDTStart()` first, or `NewRRule` uses the
  current time and the schedule moves.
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
properties of one component, and the VTIMEZONE components that define its TZIDs
(see [below](#calendar-components-and-vtimezone)). Any other TZID must be a zone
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

## Calendar components and VTIMEZONE

Since v1.15.0 text is read by component, and VTIMEZONE definitions in it are
used (see [usage](usage.md#calendar-text-and-vtimezone)).

### Components

- The rule or set comes from one candidate component: bare properties, a VEVENT,
  VTODO or VJOURNAL (optionally inside a VCALENDAR), or a VCALENDAR's own
  properties. A calendar with several events is not supported: pass one event's
  text.
- These are errors in both default and Lenient mode: a BEGIN with no END, an END
  with no BEGIN or that does not match its BEGIN, a BEGIN or END with no
  component name, more than one candidate component (two events, two VCALENDARs,
  bare properties beside a VCALENDAR or an event, or rule properties in the
  VCALENDAR beside an event), a VTIMEZONE anywhere but at the top or directly in
  the VCALENDAR, a component other than STANDARD or DAYLIGHT inside a VTIMEZONE,
  and two VTIMEZONEs with the same TZID. v1.14.0 ignored BEGIN and END lines, so
  stored text with such a structure parsed then; see the
  [changelog](../CHANGELOG.md) for the migration.
- Nested components without a VTIMEZONE have no depth limit. A component name
  longer than 8 KiB is an error.
- The rule entry points accept only DTSTART and RRULE inside the component; use
  a set entry point for a whole event.

### VTIMEZONE definitions

- A VTIMEZONE has exactly one TZID and at least one STANDARD or DAYLIGHT
  observance. Each observance has exactly one DTSTART, TZOFFSETFROM and
  TZOFFSETTO and at most one RRULE. DTSTART and RDATE values are local
  date-times (no DATE, PERIOD, UTC or TZID); UNTIL is a UTC date-time. Offsets are
  `+HHMM` or `+HHMMSS` with hours 00 to 23; `-0000` is rejected. Other
  properties, including `X-` properties, TZURL and the RFC 7808 ones, are
  ignored; TZURL is never fetched.
- An observance's onsets are its RRULE's occurrences, which include DTSTART only
  when the rule produces it, and its RDATEs; without an RRULE, its DTSTART and
  RDATEs. Each is read in the observance's TZOFFSETFROM. RDATEs are onsets
  whatever UNTIL and COUNT say. Identical onsets at one instant count once;
  conflicting ones are an error.
- Before the earliest onset, its TZOFFSETFROM applies, named numerically (such
  as `+0130`), as daylight time when that onset is STANDARD.
- Supported zone profile: observance rules with FREQ=YEARLY and RFC 5545 rule
  parts only (no inline DTSTART or BYEASTER), every offset within 24 hours of
  UTC, each change at most 24 hours, and changes more than 72 hours apart. Every
  IANA zone's history from 1970 to 2037 fits it. A VTIMEZONE outside it is an
  error.
- A compiled zone's offsets are supported until 9999-12-31 00:00 UTC. Open rules
  run to the end of local year 9999, and the last offset stays in force after the
  last onset. An onset in local year 10000, which in a zone east of UTC can fall
  on the last UTC day of 9999, is not expanded.
- A compiled zone lists its transitions explicitly up to year 9999, with no POSIX
  TZ rule for later times. A zone with yearly daylight saving changes holds about
  16,000 transitions, about 150 KB. Compiling it takes on the order of 20 ms and
  3 MB of allocation on a current desktop, since its rules are expanded to year
  9999. Every parse of text that carries a VTIMEZONE compiles it, even when no
  value uses it, and nothing is cached between parses. To parse many texts in the
  same zone, compile it once with `ParseVTimezone`, supply it through
  `Parser.Resolver`, and leave the VTIMEZONE out of the text.
- `String()` writes the TZID name only, never the VTIMEZONE; see
  [writing back](usage.md#writing-back).
- A zone named `UTC` whose offset changes, such as a VTIMEZONE with `TZID:UTC`
  at `+0000` in winter and `+0100` in summer, used in code for a DTSTART at a
  zero offset, is written with `Z`. Read back, even with the VTIMEZONE prepended,
  the rule is anchored to UTC, so its summer occurrences are an hour later. Go
  1.16 cannot tell such a location from `time.FixedZone("UTC", 0)`, which keeps
  `Z`. Parsed text is not affected: it writes the TZID. A DTSTART at a non-zero
  offset in a location named `UTC` is written with its TZID and local time.

### Limits

Compiling VTIMEZONEs is bounded in time and memory. Exceeding a limit is an
error that starts with `VTIMEZONE <tzid>:`, or `VTIMEZONE (line N):` (N
is its BEGIN line) when the error comes before its TZID is read, such as the
count and size limits, and names the limit; nothing is truncated. Text
without a VTIMEZONE meets none of these limits, apart from the 8 KiB component
name above.

| Limit | Value |
|---|---|
| VTIMEZONE components in one parse | 64 |
| Size of one VTIMEZONE (its unfolded lines) | 256 KiB |
| Length of one unfolded line in a VTIMEZONE | 8 KiB |
| Observances per VTIMEZONE | 1,000 |
| RDATE values per VTIMEZONE | 10,000 |
| Values in one list part of an observance RRULE | 64 |
| BYHOUR × BYMINUTE × BYSECOND list sizes in one observance RRULE | 24 |
| Estimated expansion cost (years scanned, weighted for BYSETPOS and list filters, or the rule's memory footprint if larger) | 40,000 per VTIMEZONE, 160,000 per parse |
| Raw onsets, before identical ones merge | 100,000 per VTIMEZONE, 400,000 per parse |
| Iterator work, a backstop to the estimate | 48 million units per VTIMEZONE, 192 million per parse |
| Distinct offsets, flags and names besides the time before the first onset | 255 per VTIMEZONE |
| Bytes of zone names, one terminating byte each included | 255 per VTIMEZONE |

The limits bound what VTIMEZONE processing adds. Reading and unfolding the text
costs time and memory in proportion to its size, as in v1.14.0, before any limit
is checked: bound the size of untrusted input yourself.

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
