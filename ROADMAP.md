# rrule-go roadmap

Last updated: December 15, 2026

rrule-go is a maintained Go library for evaluating calendar recurrence rules. Our first priority is predictable, safe behavior under [RFC 5545](https://www.rfc-editor.org/rfc/rfc5545.html). We also add selected scheduling conveniences inspired by [python-dateutil](https://github.com/dateutil/dateutil) where they solve practical problems for Go applications.

This page lists the planned milestones and what each is meant to contain. It states intent and order, not dates or promises. Release notes and tagged releases record what has actually shipped; see the [changelog](CHANGELOG.md). For a feature-by-feature view of what rrule-go supports next to RFC 5545 and python-dateutil, and which milestone covers each gap, see the [feature comparison](docs/features.md) or its [interactive version](https://kentonium3.github.io/rrule-go/).

## Milestones

| Milestone | Theme | Planned content | Status |
| --- | --- | --- | --- |
| [1.13.0](https://github.com/kentonium3/rrule-go/milestone/7) | Everyday query and copy APIs | Retrieve up to N occurrences after a time without restarting iteration ([#42](https://github.com/kentonium3/rrule-go/issues/42)). Count occurrences ([#43](https://github.com/kentonium3/rrule-go/issues/43)) and test whether a time is one ([#44](https://github.com/kentonium3/rrule-go/issues/44)). Copy or revise a rule safely, so that changing one rule, or adding it to a `Set`, never alters another ([#45](https://github.com/kentonium3/rrule-go/issues/45)). Stop an iteration or a range query that is in progress, for example when a request is cancelled or a deadline passes ([#38](https://github.com/kentonium3/rrule-go/issues/38)). Stop at UNTIL in every time zone, not only UTC ([#46](https://github.com/kentonium3/rrule-go/issues/46)). | Next |
| [2.0.0](https://github.com/kentonium3/rrule-go/milestone/3) | Composition and larger extensions | Candidate work that needs user examples and design first; see below. A major version will mark a deliberate compatibility boundary, not merely new features. | Needs design |

Correctness fixes are not held for feature milestones: a crash, hang or RFC violation can get a patch release of its own.

**Planned, milestone not yet chosen:** RDATE values of type PERIOD ([§3.8.5.2](https://www.rfc-editor.org/rfc/rfc5545.html#section-3.8.5.2)). The period's start becomes an occurrence, and `Set.String()` writes the value back as PERIOD ([#34](https://github.com/kentonium3/rrule-go/issues/34)).

**Not planned:** the leap second `BYSECOND=60`. Rules with it are accepted, but second 60 never occurs, because Go's `time` package has no leap seconds. A concrete need can reopen this.

## Needs design before scheduling

- **Several rules in one schedule.** `Set` holds one inclusion rule, and assigning another replaces it. A composition API could merge independent schedules into one ordered stream with exclusions, which is python-dateutil's largest remaining advantage. RFC 5545 leaves several RRULE properties in one component undefined ([§3.8.5.3](https://www.rfc-editor.org/rfc/rfc5545.html#section-3.8.5.3)), so this would be an application-level extension. Open questions: a new type or an additive API, how each component keeps its own DTSTART, COUNT, UNTIL and time zone, what is copied or shared, and how composite schedules are serialized.
- **Recurring exclusions (EXRULE).** RFC 5545 removed EXRULE ([Appendix A.3](https://www.rfc-editor.org/rfc/rfc5545.html#appendix-A.3)); the parser reads it but evaluation ignores it. It could follow composition as an explicit extension if there is demand.
- **Skipping invalid dates (RFC 7529 SKIP).** Monthly rules on the 29th to 31st skip short months, as RFC 5545 requires. [RFC 7529](https://www.rfc-editor.org/rfc/rfc7529.html) adds `SKIP=BACKWARD` and `SKIP=FORWARD` to move such occurrences instead.
- **Optional caching.** Repeated queries start a fresh iteration. A benchmark study on realistic workloads comes before any cache design.

## Exploratory

These are proposals for feedback, not an implementation queue. Each needs a concrete use and, for most, its own package boundary.

| Candidate | What would justify it |
| --- | --- |
| Calendar arithmetic like dateutil's [`relativedelta`](https://dateutil.readthedocs.io/en/stable/relativedelta.html) | Month arithmetic with end-of-month clamping, nth-weekday adjustment and calendar differences, which Go's `time` normalization does not give. |
| Public gap and fold utilities | Applications need to inspect nonexistent or repeated wall times before building a schedule. |
| Standalone Easter calculations | Consumers need Western, Orthodox or Julian Easter beyond the internal BYEASTER support. |
| Broader ISO 8601 parsing | Week dates or other forms beyond the RFC 5545 formats and Go's layouts. |
| VTIMEZONE support | Calendar imports that carry time zone definitions instead of IANA names. A substantial design. |

Recreating Go's time zone facilities, or full python-dateutil parity, is not a goal.

## How we choose work

- **RFC 5545 is authoritative** for standard behavior. Where earlier code or python-dateutil differs from it, this library follows the RFC. Python output is a comparison input, not proof of correctness. Extensions such as BYEASTER stay identified as extensions.
- **Safety first:** anything that can crash or hang a service on accepted input comes before features.
- **Compatibility:** existing callers keep working. Behavior changes only where it breaks the RFC, with migration notes; additions ship in minor releases. Go 1.16 remains the minimum unless a documented proposal changes it.
- **Evidence:** behavior changes need focused regression tests, an RFC rationale, compatibility comparisons against the previous release, race testing, fuzzing and review independent of the implementer. Performance features need reproducible benchmarks.

## Released

- **v1.12.2** ([GHSA-3v97-p5xq-873w](https://github.com/kentonium3/rrule-go/security/advisories/GHSA-3v97-p5xq-873w)): one call to `Next` no longer builds a whole period of a dense rule, which could take gigabytes of memory.
- **v1.12.1:** only ASCII letters fold to upper case, and an RRULE line without a colon is rejected again (`Parser{Lenient: true}` keeps the earlier reading in sets).
- **v1.12.0** ([milestone 1.12.0](https://github.com/kentonium3/rrule-go/milestone/6)): rule and set text is read as calendar applications export it, `Parser.Resolver` maps TZIDs Go cannot load, `Set.String()` output parses back, and RDATE and EXDATE DATE values stay DATE.
- **v1.11.1** ([#27](https://github.com/kentonium3/rrule-go/issues/27), [#28](https://github.com/kentonium3/rrule-go/issues/28)): a rule starting in year 0 iterates for every frequency, and one `RRule` or `Set` can be iterated from several goroutines without a data race.
- **v1.11.0** ([#15](https://github.com/kentonium3/rrule-go/issues/15), [#25](https://github.com/kentonium3/rrule-go/issues/25)): parsing rejects rule forms RFC 5545 forbids, with `Parser{Lenient: true}` for stored rules, and rule-set errors report their cause.
- **v1.10.0** ([#14](https://github.com/kentonium3/rrule-go/issues/14)): a generated local time inside a spring-forward gap is interpreted with the offset before the gap and counted, as [Erratum 4271](https://www.rfc-editor.org/errata/eid4271) requires.
- **v1.9.0** ([#5](https://github.com/kentonium3/rrule-go/issues/5), [#6](https://github.com/kentonium3/rrule-go/issues/6), [#7](https://github.com/kentonium3/rrule-go/issues/7)): sub-daily rules across daylight-saving changes, preserved and validated DTSTART/UNTIL forms, and repeated BY values; the module path changed (see [MIGRATION.md](MIGRATION.md)).
- **v1.8.3:** panics and a hang on accepted rules, and long scans with UTC UNTIL.

## Feedback

Feedback is most useful with a concrete schedule or input, the output you want, your constraints and your current workaround. For composition, show the component schedules and the intended union or exclusions; for caching, describe query frequency, schedule age, latency and memory limits. Open a [project issue](https://github.com/kentonium3/rrule-go/issues) to contribute an example or discuss a candidate.
