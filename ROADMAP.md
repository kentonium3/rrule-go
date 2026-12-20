# rrule-go roadmap

Last updated: December 20, 2026

rrule-go is a maintained Go library for evaluating calendar recurrence rules. Our first priority is predictable, safe behavior under [RFC 5545](https://www.rfc-editor.org/rfc/rfc5545.html). We also add selected scheduling conveniences inspired by [python-dateutil](https://github.com/dateutil/dateutil) where they solve practical problems for Go applications.

This page lists the planned milestones and what each is meant to contain. It states intent and order, not dates or promises. Release notes and tagged releases record what has actually shipped; see the [changelog](CHANGELOG.md). For a feature-by-feature view of what rrule-go supports next to RFC 5545 and python-dateutil, and which milestone covers each gap, see the [feature comparison](https://kentonium3.github.io/rrule-go/) (also as [plain text](docs/features.md)). A [formatted version of this roadmap](https://kentonium3.github.io/rrule-go/roadmap.html), linked to the comparison row by row, is on the project site.

## Milestones

| Milestone | Theme | Planned content | Status |
| --- | --- | --- | --- |
| [1.16.0](https://github.com/kentonium3/rrule-go/milestone/10) | RSCALE and SKIP | [RFC 7529](https://www.rfc-editor.org/rfc/rfc7529.html) `RSCALE=GREGORIAN` with `SKIP=BACKWARD` or `SKIP=FORWARD`, which move an occurrence on a missing date (such as the 31st of a short month) instead of skipping it. Rules without them are unchanged. | When users ask for it |

Correctness fixes are not held for feature milestones: a crash, hang or RFC violation can get a patch release of its own.

**Not planned:** the leap second `BYSECOND=60`. Rules with it are accepted, but second 60 never occurs, because Go's `time` package has no leap seconds. A concrete need can reopen this.

## Needs design before scheduling

Each of these can ship in 1.x as an opt-in addition: existing rules and sets keep their current results unless a caller asks for the new behavior. Each waits for a concrete user example.

- **Several rules in one schedule.** `Set` holds one inclusion rule, and assigning another replaces it. A composition API could merge independent schedules into one ordered stream with exclusions, which is python-dateutil's largest remaining advantage. RFC 5545 leaves several RRULE properties in one component undefined ([§3.8.5.3](https://www.rfc-editor.org/rfc/rfc5545.html#section-3.8.5.3)), so this would be an application-level extension. Open questions: a new type or a parser option, how each component keeps its own DTSTART, COUNT, UNTIL and time zone, what is copied or shared, and how composite schedules are serialized.
- **Recurring exclusions (EXRULE).** RFC 5545 removed EXRULE ([Appendix A.3](https://www.rfc-editor.org/rfc/rfc5545.html#appendix-A.3)); the parser reads it but evaluation ignores it. It could follow composition as an explicit extension.
- **Optional caching.** Repeated queries start a fresh iteration, and every parse of a TZID loads its zone again with `time.LoadLocation`. A benchmark study on realistic workloads comes before any cache design.
- **Occurrences with a duration.** Queries today see only occurrence starts, so `Between` misses an event that began before the window and is still running inside it. An event length, given by the caller or read from a VEVENT's DTEND or DURATION (which the parser now reads past but ignores), would allow queries for occurrences that overlap a window or are in progress at an instant. Open questions: where the length lives (rule, set or query), how DATE values and nominal durations such as `P1D` behave across a daylight-saving change, and how RDATE periods with their own ends fit in.
- **Text and JSON encoding.** `RRule` and `Set` could implement `encoding.TextMarshaler` and `encoding.TextUnmarshaler`, so they encode to JSON, YAML or a database column as their RFC 5545 text without glue code. Open questions: whether decoding uses default or lenient parsing, and how a caller supplies a `Parser.Resolver`.
- **Reverse iteration.** `Before` returns one occurrence; nothing returns the last N occurrences before a time, as `AfterN` does after one. A backward iterator or a `BeforeN` query would serve history views. Open question: whether it can reuse the positioned search of v1.14.0's queries rather than walking from DTSTART.

## Exploratory

These are proposals for feedback, not an implementation queue. Each needs a concrete use and, for most, its own package boundary.

| Candidate | What would justify it |
| --- | --- |
| Calendar arithmetic like dateutil's [`relativedelta`](https://dateutil.readthedocs.io/en/stable/relativedelta.html) | Month arithmetic with end-of-month clamping, nth-weekday adjustment and calendar differences, which Go's `time` normalization does not give. |
| Public gap and fold utilities | Applications need to inspect nonexistent or repeated wall times before building a schedule. |
| Standalone Easter calculations | Consumers need Western, Orthodox or Julian Easter beyond the internal BYEASTER support. |
| Broader ISO 8601 parsing | Week dates or other forms beyond the RFC 5545 formats and Go's layouts. |
| Splitting a series | Calendar edits to "this and following events" ([RFC 5545 RANGE=THISANDFUTURE](https://www.rfc-editor.org/rfc/rfc5545.html#section-3.2.13)) end one rule before a chosen occurrence and start another there, adjusting COUNT, UNTIL, RDATE and EXDATE. Applications write this by hand today. |

Recreating Go's time zone facilities, or full python-dateutil parity, is not a goal.

## Version 2.0

No 2.0 is scheduled. Every item above fits in 1.x without breaking existing callers. A 2.0 is reserved for changes that can't be made any other way, such as how an unset `ROption` time is represented, or the defaults for several RRULEs and EXRULE. It would use the module path `github.com/kentonium3/rrule-go/v2`, so a program can import both versions while it migrates. Release candidates would come first, and 1.x would keep receiving fixes for a stated period.

## How we choose work

- **RFC 5545 is authoritative** for standard behavior. Where earlier code or python-dateutil differs from it, this library follows the RFC. Python output is a comparison input, not proof of correctness. Extensions such as BYEASTER stay identified as extensions.
- **Safety first:** anything that can crash or hang a service on accepted input comes before features.
- **Compatibility:** existing callers keep working. Behavior changes only where it breaks the RFC, with migration notes; additions ship in minor releases. Go 1.16 remains the minimum unless a documented proposal changes it.
- **Evidence:** behavior changes need focused regression tests, an RFC rationale, compatibility comparisons against the previous release, race testing, fuzzing and review independent of the implementer. Performance features need reproducible benchmarks.

## Released

- **v1.15.0** (2026-12-20, [milestone 1.15.0](https://github.com/kentonium3/rrule-go/milestone/9)): calendar text is read by component, a VTIMEZONE in the text defines its TZID, and `ParseVTimezone` compiles one into a `*time.Location` for `Parser.Resolver` ([#64](https://github.com/kentonium3/rrule-go/issues/64)).
- **v1.14.0** (2026-12-19, [milestone 1.14.0](https://github.com/kentonium3/rrule-go/milestone/8)): RDATE values of type PERIOD are accepted ([#56](https://github.com/kentonium3/rrule-go/issues/56)); RDATE and EXDATE times in a daylight-saving gap or fold resolve as DTSTART does ([#58](https://github.com/kentonium3/rrule-go/issues/58)); eligible `Between`, `After`, `AfterN` and `Contains` queries start near the queried instant instead of at DTSTART, with identical results ([#41](https://github.com/kentonium3/rrule-go/issues/41)); and BYEASTER with a DTSTART before year 0 no longer panics ([#61](https://github.com/kentonium3/rrule-go/issues/61)).
- **v1.13.0** (2026-12-16, [milestone 1.13.0](https://github.com/kentonium3/rrule-go/milestone/7)): `AfterN`, `Count` and `Contains` answer everyday queries in one walk; `Clone` copies a rule or set without sharing state; `IteratorContext` and `BetweenContext` stop an evaluation when a context is done; UNTIL stops iteration in every time zone; and mixed numbered and plain BYDAY values match either entry ([#48](https://github.com/kentonium3/rrule-go/issues/48), contributed in [#49](https://github.com/kentonium3/rrule-go/pull/49)).
- **v1.12.2** (2026-12-15, [GHSA-3v97-p5xq-873w](https://github.com/kentonium3/rrule-go/security/advisories/GHSA-3v97-p5xq-873w)): one call to `Next` no longer builds a whole period of a dense rule, which could take gigabytes of memory.
- **v1.12.1** (2026-12-12): only ASCII letters fold to upper case, and an RRULE line without a colon is rejected again (`Parser{Lenient: true}` keeps the earlier reading in sets).
- **v1.12.0** (2026-12-12, [milestone 1.12.0](https://github.com/kentonium3/rrule-go/milestone/6)): rule and set text is read as calendar applications export it, `Parser.Resolver` maps TZIDs Go cannot load, `Set.String()` output parses back, and RDATE and EXDATE DATE values stay DATE.
- **v1.11.1** (2026-12-07, [#27](https://github.com/kentonium3/rrule-go/issues/27), [#28](https://github.com/kentonium3/rrule-go/issues/28)): a rule starting in year 0 iterates for every frequency, and one `RRule` or `Set` can be iterated from several goroutines without a data race.
- **v1.11.0** (2026-12-07, [#15](https://github.com/kentonium3/rrule-go/issues/15), [#25](https://github.com/kentonium3/rrule-go/issues/25)): parsing rejects rule forms RFC 5545 forbids, with `Parser{Lenient: true}` for stored rules, and rule-set errors report their cause.
- **v1.10.0** (2026-12-07, [#14](https://github.com/kentonium3/rrule-go/issues/14)): a generated local time inside a spring-forward gap is interpreted with the offset before the gap and counted, as [Erratum 4271](https://www.rfc-editor.org/errata/eid4271) requires.
- **v1.9.0** (2026-10-29, [#5](https://github.com/kentonium3/rrule-go/issues/5), [#6](https://github.com/kentonium3/rrule-go/issues/6), [#7](https://github.com/kentonium3/rrule-go/issues/7)): sub-daily rules across daylight-saving changes, preserved and validated DTSTART/UNTIL forms, and repeated BY values; the module path changed (see [MIGRATION.md](MIGRATION.md)).
- **v1.8.3** (2026-10-25): panics and a hang on accepted rules, and long scans with UTC UNTIL.

## Feedback

Feedback is most useful with a concrete schedule or input, the output you want, your constraints and your current workaround. For composition, show the component schedules and the intended union or exclusions; for caching, describe query frequency, schedule age, latency and memory limits. Open a [project issue](https://github.com/kentonium3/rrule-go/issues) to contribute an example or discuss a candidate.
