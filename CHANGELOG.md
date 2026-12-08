# Changelog

Notable changes to this maintained fork are recorded here, newest first. The format
is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).
Released sections describe tagged code; Unreleased describes changes on main that
are not yet tagged. Future intentions belong in [ROADMAP.md](ROADMAP.md).

## [Unreleased]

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

[Unreleased]: https://github.com/kentonium3/rrule-go/compare/v1.11.1...main
[1.11.1]: https://github.com/kentonium3/rrule-go/compare/v1.11.0...v1.11.1
[1.11.0]: https://github.com/kentonium3/rrule-go/compare/v1.10.0...v1.11.0
[1.10.0]: https://github.com/kentonium3/rrule-go/compare/v1.9.0...v1.10.0
[1.9.0]: https://github.com/kentonium3/rrule-go/compare/v1.8.3...v1.9.0
[1.8.3]: https://github.com/kentonium3/rrule-go/tree/v1.8.3
