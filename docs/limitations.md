# Supported boundaries and known limitations

These describe the maintained v1.11.0 implementation, with the Unreleased changes
in the changelog (planned for v1.11.1). They are not a promise of
complete iCalendar component support. The [changelog](../CHANGELOG.md) owns
release-specific corrections, and the [time-zone guide](timezones.md) explains
date/time behavior.

## Representation and compatibility

- Recurrence calculations use second precision; sub-second components are
  truncated. `NewRRule` accepts BYSECOND 0–59, not leap-second value 60, although
  RFC 5545 allows 60. The text parser accepts `BYSECOND=60`, so
  `StrToROption("FREQ=MINUTELY;BYSECOND=60")` succeeds, but building an `RRule`
  from it fails.
- Calendar iteration is bounded by year 9999. When UNTIL is omitted, the effective
  default is DTSTART plus the largest Go `time.Duration`, approximately 290 years.
  Use an explicit DTSTART and an appropriate COUNT or UNTIL for predictable work.
- Years 0 to 9999 are supported. Go's zero time, 0001-01-01T00:00:00Z, means
  "not set" in `ROption.Until` and `ROption.Dtstart`, and in `Set.DTStart`. So
  `UNTIL=00010101T000000Z` is ignored and the default horizon above applies, and
  a set's DTSTART at that instant is treated as absent. An occurrence at that instant is
  returned normally. Use COUNT, or an UNTIL at another instant, instead.
- Go 1.16 remains supported. The fuzz-test file requires Go 1.18 or later.
- External positional `ROption` literals must use keyed fields in v1.9.0. See
  [migration](../MIGRATION.md) for this and the module-path change.

## Search cost and materialization

`All()` materializes the resulting slice. Large recurrence sets can therefore
use substantial memory. An iterator avoids accumulating the entire output, but
limiting emitted results alone does not bound the search for a never-matching
occurrence. The public iterator has no context/cancellation parameter.

Unreachable sub-daily clock selections terminate, and UTC rules that never match
stop at their effective UNTIL boundary. The corresponding scan optimization is
limited to UTC DTSTART; a never-matching rule in another location can still scan
to year 9999. Do not treat COUNT as a general CPU-cost limit. Applications handling
untrusted rules should retain their own validation and resource boundaries.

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
- Rule part names must be uppercase; `freq=daily` is rejected with
  `unknown RRULE property: freq`, unchanged from earlier versions.
- RFC 5545 says BYHOUR, BYMINUTE and BYSECOND must be ignored when DTSTART is a
  DATE value. This package honours them, as v1.10.0 did: with
  `DTSTART;VALUE=DATE:20270101` and `BYHOUR=9`, occurrences fall at 09:00 UTC.

RDATE and EXDATE parsing accepts DATE and DATE-TIME values. DATE inputs become
midnight instants in the applicable parsing location; do not assume their DATE
lexical form is preserved during serialization. PERIOD values are not supported.
This package is a recurrence library, not a complete VCALENDAR event parser or
an application scheduling/notification service.

## Timezone data and unusual transitions

Named zones require usable timezone data in the Go deployment environment.
Transition handling is tested against several real zones, half-hour changes and
synthetic timezone data. Its local transition profiling assumes isolated
transitions within a 72-hour window; it does not guarantee every possible custom
or historical sequence of discontinuities. Review unusual custom-zone use
against its actual rules rather than relying only on the zone's name.
