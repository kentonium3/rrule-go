# Changelog

Notable changes to this maintained fork are recorded here, newest first. The format
is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).
Released sections describe tagged code; Unreleased describes changes on main that
are not yet tagged. Future intentions belong in [ROADMAP.md](ROADMAP.md).

## [Unreleased]

## [1.15.1] - 2027-01-02

### Fixed

- **An invalid `Freq` is an error instead of a rule that never ends**
  ([#74](https://github.com/kentonium3/rrule-go/issues/74)). `NewRRule`
  accepted a `Frequency` outside `YEARLY` to `SECONDLY` with no error, and
  iterating the rule could then never end, even with COUNT set. It now returns the
  error `freq must be one of YEARLY, MONTHLY, WEEKLY, DAILY, HOURLY, MINUTELY,
  SECONDLY`. Every out-of-range value is rejected, including a few options that
  happened to terminate before, such as `Freq: -1` with `Count: 1`. Rule text is
  unaffected, because the parser already rejected unknown FREQ values.
  `Frequency.String()` returns `Frequency(<n>)` for such a value instead of
  panicking.

## [1.15.0] - 2026-12-20

### Upgrade Notes

- **Text with mismatched components is an error, in Lenient mode too**
  ([#64](https://github.com/kentonium3/rrule-go/issues/64)). Set text whose
  BEGIN and END lines do not balance (a BEGIN with no END, an END with no BEGIN,
  or an END naming another component), that holds more than one event (two
  VEVENTs, say, or bare DTSTART and RRULE lines beside a VEVENT), that has a
  VTIMEZONE inside an event, or that defines one TZID in two VTIMEZONEs, now
  fails with an error starting `components:` or `VTIMEZONE <tzid>:`, with
  `Parser{Lenient: true}` as well. v1.14.0 ignored BEGIN and END lines and read
  every DTSTART, RRULE, RDATE and EXDATE line in the text, so such stored text
  parsed, usually as a mix of the components. A VTIMEZONE that is malformed,
  over a limit or outside the supported zone profile is an error too, even when
  nothing uses it. To read such text, remove the stray BEGIN or END lines, or
  split it into one text per event, and drop a broken VTIMEZONE whose TZID
  `time.LoadLocation` or your `Parser.Resolver` can supply. Text with no BEGIN
  or END line is read exactly as before.

### Added

- **VTIMEZONE definitions in calendar text**
  ([#64](https://github.com/kentonium3/rrule-go/issues/64)). A VTIMEZONE in
  the parsed text defines its TZID for the DTSTART, RDATE, EXDATE and PERIOD
  values that name it, in both modes and wherever it appears in the text. Event
  text exported with its zones, such as Microsoft Outlook's with Windows zone
  names like `Eastern Standard Time`, now gives occurrences in the zone the
  calendar defines, with no `Parser.Resolver`. A definition takes precedence
  over an IANA zone of the same name (RFC 5545 section 3.2.19); other names
  resolve as before. Zones within the supported profile are accepted: yearly
  observance rules, offsets within 24 hours of UTC, changes of at most 24 hours
  and more than 72 hours apart. Compiling a VTIMEZONE is bounded in time and
  memory, and `String()` writes the TZID name, never the VTIMEZONE; keep the
  VTIMEZONE with the text to read it back. See
  [usage](docs/usage.md#calendar-text-and-vtimezone) and
  [limitations](docs/limitations.md#calendar-components-and-vtimezone).
- **`ParseVTimezone(text string) (*time.Location, error)`** reads one
  VTIMEZONE, optionally inside a VCALENDAR, and returns a location named by its
  TZID, for zones stored apart from the rule text. Supply it through
  `Parser.Resolver`. A TZID that no TZID parameter can hold, one with a double
  quote or a control character other than a tab, is an error.

### Changed

- **Text is read by component**
  ([#64](https://github.com/kentonium3/rrule-go/issues/64)). Every entry point
  that reads multi-line text takes the rule or set from one component: bare
  lines, a VEVENT, VTODO or VJOURNAL (optionally inside a VCALENDAR), or a
  VCALENDAR's own properties. Lines of nested components, such as a VTIMEZONE's
  DTSTART and RRULE or a VALARM's, are no longer read as the set's: v1.14.0 took
  a VTIMEZONE's observance DTSTART and RRULE as the event's. One VEVENT or
  VCALENDAR wrapper without a VTIMEZONE, and a VALARM without recurrence lines,
  give the same result as before. The rule entry points (`StrToRRule`,
  `Parser.RRule` and the `ROption` functions), which rejected any BEGIN line,
  now accept a wrapper holding just DTSTART and RRULE.

### Fixed

- **Zone names with `;`, `:` or `,` are quoted in locations used in code.** A
  DTSTART, RDATE or EXDATE in a `*time.Location` built in code whose name
  contains `;`, `:` or `,`, such as one from `ParseVTimezone`, was written as
  `TZID=Pac;Test`, which cannot be read back. `String()` now writes
  `TZID="Pac;Test"`, as it already did for parsed values (RFC 5545 section
  3.2).
- **A DTSTART in a location named `UTC` with a non-zero offset.** A DTSTART
  built in code in such a location, such as `time.FixedZone("UTC", 3600)` or a
  VTIMEZONE named `UTC`, was written as its local time with `Z`, a different
  instant. It is now written as `DTSTART;TZID=UTC:<local time>`. `time.UTC` and
  a zero-offset location named `UTC` keep `Z`. A compiled zone named `UTC` whose
  offset changes still writes a DTSTART at a zero offset with `Z`; see
  [limitations](docs/limitations.md#calendar-components-and-vtimezone).

## [1.14.0] - 2026-12-19

### Added

- **RDATE values of type PERIOD**
  ([#56](https://github.com/kentonium3/rrule-go/issues/56)). Rule-set text
  (`Parser.RRuleSet`, `Parser.RRuleSetFromLines`, `StrToRRuleSet` and the
  `StrSliceToRRuleSet` functions) accepts `RDATE;VALUE=PERIOD` in both
  parsing modes, where v1.13.0 rejected the whole set with
  `RDATE: unsupported VALUE=PERIOD`. A period is a start date-time with an
  explicit end (`20260110T090000Z/20260110T100000Z`) or a positive duration
  (`20260110T090000Z/PT1H`), with or without a TZID, and one line may list
  several. Each period's start is an occurrence, like a date-time RDATE: it is
  merged with the rule's occurrences, appears once, and an equal EXDATE removes
  it. `Set.String()` writes each period back as `RDATE;VALUE=PERIOD`, keeping
  its duration (sign and digits as written, letters upper-cased) or its end at
  the same instant, so the text parses back to the same set, with the location
  exceptions that
  [docs/limitations.md](docs/limitations.md) gives for every RDATE value. A
  period whose end is not after its start, whose duration is zero, negative or
  malformed, or whose start is a DATE is rejected in both modes with an error
  that names RDATE. EXDATE, `StrToDates` and `StrToDatesInLoc` still reject
  `VALUE=PERIOD`.

### Changed

- **Performance: queries far from DTSTART no longer walk from DTSTART**
  ([#41](https://github.com/kentonium3/rrule-go/issues/41)). `Between`,
  `After`, `AfterN` and `Contains`, on an `RRule` or a `Set`, now start
  generating occurrences shortly before the queried instant, so that work
  depends on the window asked for rather than on its distance from DTSTART,
  and queries far from DTSTART are much faster. For a rule in a zone other
  than UTC, finding where to start still takes one step per zone transition
  between DTSTART's year and the query, up to a fixed cap. Results are
  identical, including each value's location. The search still starts at
  DTSTART, at v1.13.0's cost, for a rule with COUNT, for a zoned rule built
  with Go 1.18 or earlier, for a `Set` with an RDATE at or after the query in
  another `*time.Location` (usually including a parsed `RDATE;TZID=`, unless a
  `Parser.Resolver` returns a shared location), and for a zone whose offsets
  can't be listed exactly; see
  [docs/limitations.md](docs/limitations.md#search-cost-and-materialization).
  `Iterator`, `All`, `Count`, `Before` and the context methods are unchanged.

### Fixed

- **RDATE and EXDATE times in a daylight-saving gap or fold**
  ([#58](https://github.com/kentonium3/rrule-go/issues/58)). A zoned or
  floating RDATE, EXDATE or `StrToDates` date-time at a local time that does
  not exist, or that occurs twice, now resolves as RFC 5545 section 3.3.5
  requires and as DTSTART already did: a time in a spring-forward gap uses the
  UTC offset before the gap, and a repeated time is its first occurrence. For
  example, `RDATE;TZID=America/New_York:20260308T023000` was 06:30 UTC (01:30
  EST) and is now 07:30 UTC, written back as `20260308T033000`; Berlin
  `20261025T023000` was 01:30 UTC and is now 00:30 UTC. An EXDATE at such a
  time now removes the occurrence at the corrected instant. This applies in
  both parsing modes. Parsing of times outside a gap or fold, UTC values, and
  DATE values is unchanged; stored values to check are listed in
  [MIGRATION.md](MIGRATION.md#v1140-rdate-and-exdate-times-in-a-daylight-saving-gap-or-fold). `Set.String()` writes an RDATE or EXDATE at the
  second of two repeated local times, which local digits cannot name, in UTC,
  so the text reads back to the same instant (see
  [docs/limitations.md](docs/limitations.md) for a DATE with a TZID at a
  repeated midnight).
- **BYEASTER with a DTSTART before year 0**
  ([#61](https://github.com/kentonium3/rrule-go/issues/61)). A rule with
  BYEASTER whose DTSTART is in a negative year, which only code can build,
  panicked with an integer divide by zero when iterated in some years (37 of
  the years from -1000 to -1), and gave the wrong Easter date in most others.
  It now uses the proleptic Gregorian Easter of each year. Years 0 to 9999 are
  unchanged.

## [1.13.0] - 2026-12-16

### Added

- **Copy a rule or set without sharing state, and revise a copy**
  ([#45](https://github.com/kentonium3/rrule-go/issues/45)).
  `RRule.Clone()` and `Set.Clone()` return independent copies: setters on
  either side, writes into either's option slices or RDATE and EXDATE lists,
  and adding either to a `Set` leave the other unchanged. A copy keeps how
  DTSTART, UNTIL, RDATE and EXDATE were written (floating, DATE or TZID), so
  its `String()` reads back the same. To change other options, edit
  `r.Clone().OrigOptions` and pass them to `NewRRule`; the written form of
  DTSTART and UNTIL is kept while their values are unchanged. A rule built with
  `NewRRule(r.OrigOptions)` still shares `r`'s option slices, as before; this
  is now documented, and `Clone` is the safe way to derive a rule.

- **Next N occurrences, count and membership on `RRule` and `Set`**
  ([#42](https://github.com/kentonium3/rrule-go/issues/42),
  [#43](https://github.com/kentonium3/rrule-go/issues/43),
  [#44](https://github.com/kentonium3/rrule-go/issues/44)).
  `AfterN(dt, n, inc)` returns up to n occurrences after `dt` from one walk,
  where n calls to `After` walked from the start each time. `Count()` returns
  the number of occurrences without keeping them, as `len(All())` would; it
  walks every occurrence, and returns an error if the count does not fit in
  an `int`, which is possible on 32-bit platforms. A rule, or a set's RRULE, with neither COUNT nor
  UNTIL makes it return 0 and the new `ErrUnbounded` at once (test with
  `errors.Is`); a set without an RRULE is always counted. `Contains(dt)`
  reports whether `dt` is an occurrence, comparing instants at second
  precision, and stops at the first occurrence at or after `dt`; unlike
  `After(dt, true).Equal(dt)`, it is never true for the zero time when there
  is no occurrence. On a `Set`, all three follow `All`: RDATEs added, EXDATEs
  removed, each instant once. Existing methods and their output are unchanged.

- **Stop an evaluation in progress with a context**
  ([#38](https://github.com/kentonium3/rrule-go/issues/38)).
  - **`IteratorContext(ctx)`** on `RRule` and `Set` returns an iterator and an
    error function.
    - Until `ctx` is done, the iterator yields exactly what `Iterator()`
      yields.
    - After that, it returns false for good and drops anything it had
      buffered.
    - The error function returns `ctx.Err()` if iteration stopped because of
      the context, and nil if the schedule ran out. The outcome is fixed when
      it happens, so a later cancellation can't relabel a finished iteration.
  - **`BetweenContext(ctx, after, before, inc)`** returns what `Between`
    returns, with a nil error. If it sees `ctx` done before it finishes, it
    returns the context's error and the values found so far. That list is incomplete, so don't use it
    as the answer.
  - **When the stop takes effect:** the context is checked after a bounded
    amount of work, not only between occurrences. A stop therefore takes effect
    while a sparse or never-matching rule is still searching, typically within
    a millisecond. In a `Set`, the check also runs while merging RDATEs and
    skipping EXDATEs.
  - **What a stop does not cover:** building a `Set`'s iterator copies and
    sorts its RDATE and EXDATE lists without checking the context, and
    `BetweenContext` keeps appending values the caller asked for.
  - **Unchanged:** existing methods and their output.
  - **Performance:** repeated values in a BY list, such as
    `BYYEARDAY=366,366,…`, are now evaluated once. Output is unchanged.

### Fixed

- **Mixed numbered and plain weekdays in `BYDAY` now match either entry**
  ([#48](https://github.com/kentonium3/rrule-go/issues/48)). Monthly and yearly rules
  no longer require a date to satisfy both types of weekday filter. For example,
  `FREQ=MONTHLY;BYDAY=-5MO,TU` returned nothing in a month without a fifth-last
  Monday; it now returns that month's Tuesdays. Contributed by
  [@AyushPaul26](https://github.com/AyushPaul26) in
  [#49](https://github.com/kentonium3/rrule-go/pull/49).

- **UNTIL ends iteration in every time zone**
  ([#46](https://github.com/kentonium3/rrule-go/issues/46)). A rule with UNTIL
  whose DTSTART is not in UTC (a TZID, a fixed offset, or a floating or DATE
  value read in a local zone) kept scanning after UNTIL until the year 9999
  when it matched rarely or never, so `All`, `Between`, `Before`, `After`, an
  iterator or a `Set` holding the rule could run for seconds or minutes. For
  example, `DTSTART;TZID=America/Sao_Paulo:20250209T004301` with
  `FREQ=MINUTELY;BYMONTH=10,5,11;BYHOUR=18,9;BYEASTER=2;UNTIL=20250210T035419Z`
  ran for more than 20 seconds. Iteration now stops once no later occurrence
  can be at or before UNTIL, as it already did for UTC. Occurrences are
  unchanged. A zoned rule without UNTIL that never matches now stops at its
  default horizon, about 292 years after DTSTART, as UTC rules do, instead of
  at the year 9999.

## [1.12.2] - 2026-12-15

### Security

- **One call to `Next` no longer buffers a whole period of a dense rule**
  ([GHSA-3v97-p5xq-873w](https://github.com/kentonium3/rrule-go/security/advisories/GHSA-3v97-p5xq-873w)).
  A rule without BYSETPOS that selects many days and clock times per period,
  such as `FREQ=YEARLY` with every BYMONTH, BYMONTHDAY, BYHOUR, BYMINUTE and
  BYSECOND value, made the first `Next` build every occurrence of the year
  (about 2.5 GB). The iterator now returns each occurrence as it is produced.
  This affects `RRule.Iterator`, `All`, `Between`, `Before`, `After` and every
  `Set` query. The occurrences one iterator holds no longer grow with the
  period: usually one, and never more than one, plus the instants of one
  skipped DST interval (up to 86,400, for a whole skipped day in an IANA zone),
  plus one per BYSETPOS value.
  Occurrences and `String()` output are unchanged. An iterator reads its rule as
  it goes: after `RRule.DTStart`, `RRule.Until` or `Set.DTStart` (or `Set.RRule`,
  which can reset the given rule's DTSTART), an iterator of that rule or set that
  is still in use gives unspecified results; create a new one.

## [1.12.1] - 2026-12-12

### Changed

- **Set parsing rejects an RRULE line without a colon by default.** RFC 5545
  section 3.1 requires a colon before the value. `StrToRRuleSet`,
  `Parser.RRuleSet` and the other set functions now return
  `invalid RRULE line "RRULE;FREQ=DAILY": RRULE has no ':' before its value (RFC 5545 section 3.1)`,
  which wraps `ErrNonConformingRule`. `Parser{Lenient: true}` reads the line as
  earlier versions did, so the documented fallback to lenient parsing keeps
  stored rules working; see the
  [migration guide](https://github.com/kentonium3/rrule-go/blob/main/MIGRATION.md#v1121-case-folding-and-rrule-lines-without-a-colon).

### Fixed

- **Only ASCII letters fold to upper case.** v1.12.0 used Unicode case mapping,
  which turns `ı` (U+0131) into `I` and `ſ` (U+017F) into `S`, so
  `FREQ=DAıLY` was read as `FREQ=DAILY` and `TZıD` as `TZID`. RFC 5545 names and
  enumerated values are case-insensitive for ASCII letters only. Such text is
  again an unknown name or value: a rule part or value is rejected
  (`undefined frequency: DAıLY`), and a property or parameter is ignored, as
  v1.12.0 ignores any unknown one. ASCII text in any case parses as in v1.12.0.
  A rejected value with other non-ASCII letters is printed as written
  (`undefined frequency: é`, not `É`).
- **An RRULE line without a colon is rejected again by `StrToRRule`,
  `StrToROption`, `Parser.RRule` and `Parser.ROption`.** v1.12.0 read
  `RRULE;FREQ=DAILY;COUNT=2` as a rule there; it fails with `wrong format`, as in
  v1.11.1, in both parsing modes. The same holds for such a line inside an RRULE
  value in set text (`RRULE:RRULE;FREQ=DAILY`), which v1.12.0 also accepted.

## [1.12.0] - 2026-12-12

### Added

- **`Parser.Resolver` maps TZID names that Go cannot load.** Calendar clients
  write zone names such as `Eastern Standard Time` or a name defined by their own
  VTIMEZONE. Set `rrule.Parser{Resolver: …}` to a `TZIDResolver`, or wrap a
  function with `TZIDResolverFunc`, to map such a name to a `*time.Location`. A
  name that `time.LoadLocation` loads is never passed to the resolver. `String()`
  writes a resolved TZID as it was read, quoted when it contains `;`, `:` or `,`,
  so the text parses back with the same resolver. Without a resolver, an unknown
  zone fails as before ([milestone 1.12.0](https://github.com/kentonium3/rrule-go/milestone/6)).

### Changed

- **Rule text is read as RFC 5545 content lines, in both parsing modes.** Text
  that calendar clients send now parses without cleaning by the caller
  ([milestone 1.12.0](https://github.com/kentonium3/rrule-go/milestone/6)):
  - CRLF, LF and bare-CR line endings;
  - folded lines: a line break followed by one space or tab joins the next line
    to the one before;
  - property, parameter and rule-part names, and the values of `FREQ`, `WKST`,
    `BYDAY`, `VALUE` and the `T` and `Z` of date-times, in any case
    (`freq=daily` is `FREQ=DAILY`; TZID values keep their case);
  - parameters on DTSTART, RDATE and EXDATE other than `TZID` and `VALUE`,
    including `X-` parameters, and parameters on an RRULE line, are ignored;
  - quoted parameter values, such as `TZID="America/New_York"`; `;`, `:` and `,`
    inside the quotes do not split the line.
- **`BYSECOND=60` is accepted and never occurs.** RFC 5545 allows 60 for a leap
  second, which Go time cannot represent. `NewRRule` and both parsing modes now
  accept it; a rule whose BYSECOND list is only 60 has no occurrences, and
  `BYSECOND=0,60` gives the occurrences of `BYSECOND=0`. With a DATE DTSTART,
  BYSECOND is ignored altogether (see below), 60 included. Values above 60 are
  still rejected.
- **DATE RDATE and EXDATE values are written as DATE.** A value read as
  `RDATE;VALUE=DATE:20260110` (without a TZID) is now written back by
  `Set.String()` in that form instead of as a midnight date-time, so it reads back
  as a DATE value. An RDATE whose midnight differs from midnight in the set's
  DTSTART zone (for example beside a DTSTART given inside the RRULE in another
  zone) is still written as a date-time in its own zone, as before, because a
  DATE would read back in the DTSTART's zone. Values added
  with `RDate`, `ExDate`, `SetRDates` or `SetExDates` are written as before.
- **With a DATE DTSTART, BYHOUR, BYMINUTE and BYSECOND have no effect**, as RFC
  5545 section 3.3.10 requires. `DTSTART;VALUE=DATE:20270101` with
  `RRULE:FREQ=DAILY;BYHOUR=9` now gives occurrences at midnight, not 09:00; the
  parts are still written back by `String()`. This applies to
  `Parser{Lenient: true}` too: it is one of the named exceptions to Lenient
  evaluating stored rules exactly as v1.10.0 did.
- **A date-only EXDATE excludes every occurrence on that date.** In a set whose
  DTSTART has a time, `EXDATE;VALUE=DATE:20260102` (without a TZID) used to
  exclude only the instant midnight; it now excludes every occurrence, from the
  RRULE or an RDATE, whose date in its own time zone is 2026-01-02 (RFC 5545
  section 3.8.5.1). An EXDATE with a time, or a DATE EXDATE with a TZID, still
  excludes one instant. This also applies to `Parser{Lenient: true}`.
- **An indented line after an ignored line is joined to it.** A line that starts
  with a space or tab is a folded continuation of the line before (RFC 5545
  section 3.1), even when that line is a property the set parser ignores. Set text
  that relied on such a line being read on its own now loses it. This also
  applies to `Parser{Lenient: true}`.
- **New error texts for input that was already rejected:** an unterminated quote
  in a parameter value (`DTSTART: unterminated quoted parameter value`), a
  `VALUE` other than DATE or DATE-TIME (`RDATE: unsupported VALUE=PERIOD`), and
  resolver failures (`TZID "<name>": …; resolver: …` and
  `TZID "<name>": resolver returned no location`).
- **Migration: unkeyed `Parser` literals no longer compile.** `Parser` has a new
  field, so `rrule.Parser{true}` fails to build; write
  `rrule.Parser{Lenient: true}`. Keyed literals and the zero value are unaffected.
  The [migration guide](https://github.com/kentonium3/rrule-go/blob/main/MIGRATION.md#v1120-calendar-text) lists the changes that
  can alter results for stored rules.

### Fixed

- **Set text with a non-ASCII property name no longer panics.** A property name
  that grows in bytes when upper-cased (for example one starting with `ɐ`) made
  `StrToRRuleSet`, `StrSliceToRRuleSet`, `Parser.RRuleSet`,
  `Parser.RRuleSetFromLines` and the two-line DTSTART+RRULE form of `ROption` panic
  with a slice bounds error. Such a line is now read like any other unknown
  property. A single RRULE value was not affected.

## [1.11.1] - 2026-12-07

### Fixed

- **A DTSTART in year 0 no longer panics or skips year 0.** Year 0 of the
  proleptic Gregorian calendar (1 BCE) is a valid year in Go and in the parser,
  but MONTHLY and WEEKLY rules starting there panicked with an index out of range,
  and YEARLY rules, including BYEASTER, skipped year 0 and began in year 1. Every
  frequency now starts at DTSTART in year 0 and includes the year-0 occurrences.
  Rules that start in any other year are unchanged
  ([#27](https://github.com/kentonium3/rrule-go/issues/27)).
- **An occurrence at 0001-01-01T00:00:00Z is no longer returned twice by a set.**
  When two of a `Set`'s sources produced that instant, which is Go's zero time
  (an RRULE and an RDATE, or two RDATEs), the set returned it twice
  ([#27](https://github.com/kentonium3/rrule-go/issues/27)).
- **Iterating an `RRule` or `Set` from several goroutines at once is race-free.**
  Iteration wrote to the value it read, so concurrent `Iterator`, `All`, `Between`,
  `Before` or `After` calls on one shared `RRule` or `Set` were a data race. They no
  longer write to it. Modifying a rule or set while another goroutine iterates it
  still needs your own lock; see [Concurrency](https://github.com/kentonium3/rrule-go/blob/main/docs/usage.md#concurrency)
  ([#28](https://github.com/kentonium3/rrule-go/issues/28)).
- **Iterating a `Set` no longer reorders its RDATE and EXDATE lists.** After any
  iteration, `GetRDate`, `GetExDate`, `Recurrence` and `String` returned the dates
  sorted. They now keep the order in which the dates were added. Occurrences are
  unchanged ([#28](https://github.com/kentonium3/rrule-go/issues/28)).

## [1.11.0] - 2026-12-07

### Added

- **`Parser` selects strict or lenient rule-text parsing.** The zero value,
  `rrule.Parser{}`, parses exactly as the `StrTo…` functions do. `rrule.Parser{Lenient: true}`
  accepts every rule that v1.10.0 accepted and evaluates it as v1.10.0 did, so
  stored rules can still be loaded and migrated. Its methods `ROption`, `RRule`,
  `RRuleSet` and `RRuleSetFromLines` mirror `StrToROptionInLocation`, `StrToRRule`,
  `StrToRRuleSet` and `StrSliceToRRuleSetInLoc`
  ([#15](https://github.com/kentonium3/rrule-go/issues/15)).
- **`ErrNonConformingRule` identifies the newly rejected rule forms.** Test for it
  with `errors.Is`. It is wrapped only by the checks that `Parser{Lenient: true}`
  skips, and it names the first fault found; errors that v1.10.0 already returned
  keep their text and do not wrap it
  ([#15](https://github.com/kentonium3/rrule-go/issues/15)).

### Changed

- **Default parsing rejects rule text that RFC 5545 section 3.3.10 forbids.**
  This breaks loading stored rules in these forms, which v1.10.0 accepted;
  `rrule.Parser{Lenient: true}` is the migration path (see the
  [migration guide](MIGRATION.md#v1110-parsing-rejects-non-conforming-rules)).
  `StrToROption`, `StrToROptionInLocation`, `StrToRRule`, `StrToRRuleSet`,
  `StrSliceToRRuleSet` and `StrSliceToRRuleSetInLoc` now reject:
  - a value that breaks its part's grammar, such as a sign or more than two digits
    on BYHOUR, BYMINUTE, BYSECOND or BYMONTH (`BYHOUR=+9`, `BYHOUR=009`),
    too many digits on BYMONTHDAY, BYWEEKNO, BYYEARDAY or BYSETPOS
    (`BYWEEKNO=005`), a zero or three-digit BYDAY number (`BYDAY=0MO`,
    `BYDAY=001MO`), or a number in WKST (`WKST=1MO`);
  - a rule part written twice (`FREQ=DAILY;FREQ=WEEKLY`), including an inline DTSTART;
  - COUNT below 1 or written with a sign (`COUNT=0`, `COUNT=-1`, `COUNT=+3`);
  - INTERVAL of 0 or written with a plus sign (`INTERVAL=0`, `INTERVAL=+2`);
    a negative INTERVAL keeps its existing error;
  - COUNT together with UNTIL (`COUNT=3;UNTIL=20270201T000000Z`);
  - BYWEEKNO when FREQ is not YEARLY (`FREQ=MONTHLY;BYWEEKNO=2`);
  - BYYEARDAY with FREQ=DAILY, WEEKLY or MONTHLY (`FREQ=MONTHLY;BYYEARDAY=10`);
  - BYMONTHDAY with FREQ=WEEKLY (`FREQ=WEEKLY;BYMONTHDAY=5`);
  - a numbered BYDAY when FREQ is not MONTHLY or YEARLY (`FREQ=DAILY;BYDAY=1MO`);
  - a numbered BYDAY with FREQ=YEARLY and BYWEEKNO
    (`FREQ=YEARLY;BYWEEKNO=2;BYDAY=1MO`);
  - BYSETPOS without another BY rule part (`FREQ=MONTHLY;BYSETPOS=1`).

  Each error names the part as written and what is allowed instead, ends with
  `(RFC 5545 section 3.3.10)` and wraps `ErrNonConformingRule`, for example
  `BYMONTHDAY=5 cannot be used with FREQ=WEEKLY; choose another frequency, or use
  BYDAY to pick weekdays (RFC 5545 section 3.3.10)`. Leading zeros
  (`COUNT=01`, `BYDAY=+01MO`) and FREQ in any position stay accepted. Rules
  built with `NewRRule` and EXRULE lines are not checked; lowercase part names
  were already rejected and still are
  ([#15](https://github.com/kentonium3/rrule-go/issues/15)).

### Fixed

- **Rule-set parsing reports the failing RRULE line and its cause.** Before: a
  bad RRULE line in `StrToRRuleSet` or `StrSliceToRRuleSet` could fail with
  `NewRRule failed: <nil>`, and other failures used a `StrToROption failed:` prefix.
  After: the error is `invalid RRULE line "<line>": <cause>` and wraps the cause,
  so `errors.Unwrap` and `errors.Is` reach it. Lenient parsing reports the same
  form. Update any code that matches these error strings
  ([#25](https://github.com/kentonium3/rrule-go/issues/25)).
- **The options-returning parse functions check value ranges.** Before:
  `StrToROption("FREQ=YEARLY;BYMONTH=13")` succeeded and only `NewRRule` failed.
  After: `StrToROption` and `StrToROptionInLocation` return `NewRRule`'s range
  error (`bymonth must be between 1 and 12`) at parse time. These errors do not
  wrap `ErrNonConformingRule`. BYSECOND=60 is accepted, as RFC 5545 allows a leap
  second, although `NewRRule` still limits BYSECOND to 59. `Parser{Lenient: true}`
  keeps v1.10.0's behavior
  ([#15](https://github.com/kentonium3/rrule-go/issues/15)).

## [1.10.0] - 2026-12-07

### Added

- **Security reports can also be sent by email.** [SECURITY.md](SECURITY.md) lists
  rrule-go-security@intentional.biz for reporters who can't use GitHub's private
  reporting, and names the supported release line.

- **Task-oriented documentation covers usage, time zones, design and limitations.**
  The [documentation index](docs/README.md) links the guides. Long README examples
  moved into the usage guide; root migration and release-history links remain stable.

### Changed

- **A recurrence at a nonexistent local time now produces an instance.**
  In a zone with daylight saving, a generated local time inside a spring-forward gap
  is interpreted with the UTC offset in effect before the gap, as RFC 5545
  section 3.3.5 and [Erratum 4271](https://www.rfc-editor.org/errata/eid4271) require.
  For example, daily 02:30 in New York on 2027-03-14 yields 03:30 EDT. That instance
  counts toward COUNT and takes BYSETPOS positions; v1.9.0 skipped it and did not
  count it. An instant that already occurs is still produced once,
  and BYSETPOS ranks distinct instants. Explicit DTSTART handling is unchanged.
  Check stored COUNT-bounded series that cross a spring-forward transition (they
  can now end one occurrence earlier) and BYSETPOS rules that select on transition
  days ([#14](https://github.com/kentonium3/rrule-go/issues/14)).

## [1.9.0] - 2026-10-29

### Breaking

- **The v1.9.0 module path changes to `github.com/kentonium3/rrule-go`.**
  Change source imports from `github.com/teambition/rrule-go`; the package qualifier
  remains `rrule`. Follow the [migration guide](MIGRATION.md) for dependency and
  replacement changes.

- **External positional `ROption` literals must migrate to keyed literals.**
  Before: all fields could be supplied positionally. After: unexported parsing
  metadata makes external positional literals invalid. Use, for example,
  `rrule.ROption{Freq: rrule.DAILY, Count: 3}`. Exported signatures and keyed
  callers remain supported. This compatibility exception targets v1.9.0
  ([#6](https://github.com/kentonium3/rrule-go/issues/6)).

### Upgrade Notes

- **Check retained old-path dependencies before removing a replacement.** Removing
  the protective replacement can restore upstream code without this fork's
  panic/hang fixes, even if no rrule types cross APIs. Coordinate dependency
  migration first, or keep the pinned v1.8.3 arrangement. See the
  [dependency preflight](MIGRATION.md#check-dependencies-before-changing-replacements).

- **Explicit DTSTART/UNTIL values must use a permitted pair.** DATE starts require
  DATE UNTIL; floating starts require floating UNTIL; UTC or TZID starts require
  UTC UNTIL. Mismatches, TZID on DATE or UTC values, inconsistent VALUE parameters,
  and conflicting inline/shared starts now return errors. Update those inputs
  before upgrading ([#6](https://github.com/kentonium3/rrule-go/issues/6)).

### Added

- **Issue submission forms separate bug reports, enhancement requests, and questions.**
  Forms collect recurrence examples and optional area/impact information without
  adding kind or priority labels. Security reports use the private reporting channel.
- **Project priorities and ways to help are documented.** The [roadmap](ROADMAP.md)
  separates RFC 5545 behavior from scheduling extensions. The README identifies
  the maintainer and welcomes co-maintainer and issue-triage contributions
  ([#11](https://github.com/kentonium3/rrule-go/pull/11)).
- **A changelog records this fork's release history and unreleased changes.**
- **Maintainers can validate the changelog and extract finalized release notes**
  with `go run ./tools/changelog`. CI checks the format on pull requests and main;
  version tags also require matching finalized notes.

### Changed

- **Parsed floating and DATE values retain their forms in serialized rules.**
  Before: floating values could acquire UTC syntax. After: floating values omit
  `Z`, DATE starts use canonical `VALUE=DATE`, and parsed gap starts retain their
  original nominal text. Ordinary constructors and bare fragments retain their
  documented UTC-UNTIL serialization conventions
  ([#6](https://github.com/kentonium3/rrule-go/issues/6)).

- **RFC 5545 is the documented authority for recurrence behavior.** Where the
  original port or python-dateutil disagrees with it, this fork follows the RFC
  ([#10](https://github.com/kentonium3/rrule-go/pull/10)).
- **The default branch is now `main`.** New pull requests target `main`
  ([#8](https://github.com/kentonium3/rrule-go/pull/8)).

### Fixed

- **Generated DST-gap instances are skipped before COUNT and BYSETPOS.**
  Before: nonexistent wall times could be normalized or duplicated and folds
  could choose the later offset. After: all frequencies skip generated gaps and
  choose the first fold occurrence, preserving wall-clock selectors. Parsed gap
  DTSTART uses the pre-gap offset while preserving nominal cadence, with one
  positional rank per distinct instant. A supplied `time.Time` remains an
  authoritative anchor ([#5](https://github.com/kentonium3/rrule-go/issues/5)).
  Retained transition scenarios from
  [teambition PR 66](https://github.com/teambition/rrule-go/pull/66) and TZID-on-UTC
  rejection from [PR 68](https://github.com/teambition/rrule-go/pull/68) are credited;
  expected behavior was independently derived from RFC 5545.

- **Repeated BYHOUR, BYMINUTE, and BYSECOND values no longer duplicate occurrences
  or consume extra COUNT positions.** Previously, repeated time components could
  shorten the distinct recurrence set. Thanks to
  [@ect2000](https://github.com/ect2000)
  ([#9](https://github.com/kentonium3/rrule-go/pull/9),
  [#7](https://github.com/kentonium3/rrule-go/issues/7)).

## [1.8.3] - 2026-10-25

First release of this maintained fork, based on teambition/rrule-go. It retains
the module path `github.com/teambition/rrule-go`, the public API, and Go 1.16 support.

### Fixed

- **Accepted recurrence rules no longer panic on iterator mask bounds or calendar
  advancement.** Out-of-range BYDAY ordinals, BYEASTER offsets, and very large
  INTERVAL values previously could trigger index errors. Impossible candidates
  are skipped or iteration stops safely
  ([9340b1e](https://github.com/kentonium3/rrule-go/commit/9340b1e)).
- **Unreachable sub-daily clock selections terminate.** HOURLY, MINUTELY, and
  SECONDLY rules previously could loop forever when their INTERVAL could not
  reach the requested BYHOUR, BYMINUTE, or BYSECOND values
  ([aaf7495](https://github.com/kentonium3/rrule-go/commit/aaf7495)).
- **UTC rules that never match stop at their effective UNTIL boundary.** Previously,
  they could scan to the year 9999. This correction is limited to UTC DTSTART;
  other locations retain their previous scan behavior
  ([fadad75](https://github.com/kentonium3/rrule-go/commit/fadad75)).

Earlier history belongs to the [original project](https://github.com/teambition/rrule-go).

[Unreleased]: https://github.com/kentonium3/rrule-go/compare/v1.15.1...main
[1.15.1]: https://github.com/kentonium3/rrule-go/compare/v1.15.0...v1.15.1
[1.15.0]: https://github.com/kentonium3/rrule-go/compare/v1.14.0...v1.15.0
[1.14.0]: https://github.com/kentonium3/rrule-go/compare/v1.13.0...v1.14.0
[1.13.0]: https://github.com/kentonium3/rrule-go/compare/v1.12.2...v1.13.0
[1.12.2]: https://github.com/kentonium3/rrule-go/compare/v1.12.1...v1.12.2
[1.12.1]: https://github.com/kentonium3/rrule-go/compare/v1.12.0...v1.12.1
[1.12.0]: https://github.com/kentonium3/rrule-go/compare/v1.11.1...v1.12.0
[1.11.1]: https://github.com/kentonium3/rrule-go/compare/v1.11.0...v1.11.1
[1.11.0]: https://github.com/kentonium3/rrule-go/compare/v1.10.0...v1.11.0
[1.10.0]: https://github.com/kentonium3/rrule-go/compare/v1.9.0...v1.10.0
[1.9.0]: https://github.com/kentonium3/rrule-go/compare/v1.8.3...v1.9.0
[1.8.3]: https://github.com/kentonium3/rrule-go/tree/v1.8.3
