# Design and source map

rrule-go is one Go package. Exported declarations and executable examples are
documented in the [Go API reference](https://pkg.go.dev/github.com/kentonium3/rrule-go).
This page helps contributors find the implementation; it does not duplicate the
API or define new recurrence behavior.

## From input to occurrences

1. `str.go` parses text into options and date/time descriptors, validates complete
   DTSTART/UNTIL pairs, and serializes rules and sets.
2. `rrule.go` validates option bounds, applies defaults, prepares selectors and
   constructs the recurrence iterator.
3. `civil_time.go` preserves parsed nominal anchors and handles local transition
   candidates, including gap resolution with the pre-gap offset and fold choice.
4. `rruleset.go` merges the effective rule with explicit dates and exclusions.
5. `util.go` supplies iterator/query helpers and calendar utilities.

`Iterator` produces one instant at a time. Convenience methods such as `All`,
`Between`, `Before` and `After` create iterators; they are not cached queries.
Parsing metadata is private implementation state. Callers should construct
`ROption` with keyed fields; see [migration](../MIGRATION.md).

## Positioned queries

`Between`, `After`, `AfterN` and `Contains`, on an `RRule` or a `Set`, read only
occurrences at or after their query instant x (`after` for `Between`). Since
v1.14.0 they start the rule's iterator at a period shortly before x instead of at
DTSTART, when that provably gives the same results. Occurrence generation then
depends on the window, not on its distance from DTSTART; for a zoned rule,
finding the zone's offsets still takes one step per zone transition between DTSTART's
year and the query, up to a fixed cap
([#41](https://github.com/kentonium3/rrule-go/issues/41)). The code is
`position` in `near.go`, `offsetFloor` in `near_zone.go` (`near_zone_legacy.go`
before Go 1.19), `initIteratorAt` in `rrule.go` and `iteratorAt` in
`rruleset.go`. `Iterator`, `IteratorContext`, `All`, `Count`, `Before` and the
`BetweenContext` methods still start at DTSTART.

**The rule.** Let minOffset be the smallest UTC offset that DTSTART's location
has at any instant from two days before January 1 of DTSTART's year to two days
after x, and let T be x minus max(0, -minOffset). Every period on the rule's
INTERVAL grid (years, months, weeks starting on WKST, days, or INTERVAL-spaced
clock times) has a civil start, its first civil date and time read without a
zone. The iterator starts at the latest grid period after DTSTART's own whose
civil start is at or before T. The margin is 0 in UTC and in zones east of UTC,
5 hours in New York, and as large as the zone's most negative offset elsewhere;
it relies on no assumption about time-zone data.

**Why the results are identical.** The research behind #41 proves it in three
steps:

1. Every candidate the iterator considers is a civil time minus an offset the
   location has within three days of that time. A candidate of a period before
   the starting one has a civil time before the starting period's civil start,
   and an offset at least minOffset, so it is before x.
2. Apart from a few carried fields, an iterator's state is a function of the
   period it is in. From the starting period both iterators visit the same
   periods, skip the same empty ones and stop at the same limits.
3. The carried fields (values waiting to be emitted, the last value emitted, and
   whether UNTIL was passed) can differ only by values before x, which change no
   decision about a value at or after x.

So both iterators yield the same values at or after x, in the same order, with
the same `Location()`, and end together.

**Fallbacks.** The query walks from DTSTART, exactly as v1.13.0 does, when:

- the rule has COUNT, because the count depends on every earlier period;
- x is at or before DTSTART, or no grid period after DTSTART's starts at or
  before T;
- minOffset can't be found exactly. From Go 1.19 `offsetFloor` lists the zone's
  offsets with `Time.ZoneBounds`, and gives up after 16,384 zone changes, or at a
  change Go reports ambiguously. Go 1.16 to 1.18 have
  no way to list them, so only rules in `time.UTC` are positioned there;
- in a `Set`, condition S1 fails: an RDATE at or after x has a `Location()`
  other than the rule's DTSTART location, compared by pointer. When an RDATE and
  a rule occurrence are the same instant, the merge returns the source it took a
  value from last, which depends on values before x. The two can differ only in
  their location, so S1 makes every tie at or after x a tie between equal
  values. S1 is a scan of the sorted RDATEs that builds no iterator. It is
  checked first, so a Set that fails it starts its rule at DTSTART without
  building a positioned iterator. The parser usually loads each TZID separately, so a
  parsed `RDATE;TZID=` usually fails S1 even when it names the rule's zone. UTC
  values share `time.UTC`, and a `Parser.Resolver` that returns one shared
  `*time.Location` keeps the fast path.

**Invariants.** Positioning stays correct only while these hold. They are
written on `rIterator` (1 to 4) and `Set.iteratorAt` (5):

1. The only state carried from one period to the next is the count, the values
   waiting to be emitted, the last value emitted and whether iteration has
   finished. Everything else is rebuilt from the period, cached by date, or
   scratch.
2. `position`'s period grid matches the iterator's `advance` for every FREQ.
3. Every candidate instant is a civil time minus an offset read in its day's
   window, from midnight minus one day to midnight plus two days. The range
   minOffset is taken over must cover that window; widening the window means
   widening the range.
4. COUNT rules are never positioned.
5. Set ties follow S1.

## Where behavior is checked

| Files | Primary coverage |
|---|---|
| `example_test.go` | Executable public API examples |
| `rrule_test.go`, `str_test.go`, `rruleset_test.go` | Recurrence, parsing, serialization and set behavior |
| `rrule_safety_test.go`, `rrule_reachability_test.go` | Accepted-input safety and unreachable clock selections |
| `rrule_until_test.go` | UNTIL scan behavior and regression expectations |
| `rrule_dst_test.go` | Gaps, folds, nominal anchors and positional selection |
| `str_timeforms_test.go`, `str_timeforms_api_test.go` | Date/time forms and external callers |
| `rrule_fuzz_test.go` | Bounded fuzz coverage on Go 1.18 and later |
| `near_regress_test.go`, `near_set_test.go` | Positioned queries against the full walk from DTSTART |
| `tools/changelog/` | Changelog validation and release-note extraction |

Keep the single package and its tests at the repository root. A `src/` or `lib/`
wrapper would add structure without improving the import API. `tools/` is for
maintainer utilities, not runtime dependencies.

## Documentation maintenance

Give each topic one canonical home: usage here in the guides, upgrade actions in
the root migration guide, release history in the changelog, and exported API
reference in Go comments/examples. Update the relevant page when behavior
changes, rather than copying a rule into several places.

Before proposing documentation changes, check examples against the current
library, verify relative links and heading anchors, and identify any intended
future behavior as a proposal. Keep existing root document URLs stable. Do not
turn private development records or application data into public examples.

## Fixture directories

Go's `testdata/` convention is suitable for reusable input/output fixtures read
by tests. It is not required for ordinary inline test tables, nor is it an API
source directory. This repository currently keeps its regression tables,
synthetic timezone data and fuzz seeds in Go tests.

Add fixture files only when they improve a real test. Record their schema,
provenance and expected semantics, keep them deterministic and public-safe, and
make missing/malformed data fail the test. A golden output must have a reviewed
reason to change; it must not be regenerated merely to make a failure disappear.
