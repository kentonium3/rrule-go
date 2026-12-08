<!-- Generated from docs/features.json by `go run ./tools/features generate`. Edit the JSON, not this file. -->

# Feature comparison

How rrule-go compares with RFC 5545 and python-dateutil 4.0.0, feature by feature. rrule-go began as a partial port of the rrule module from python-dateutil, the popular Python library, so dateutil shows what many users expect; RFC 5545 remains the authority on behavior. Each rrule-go gap names its milestone, or says it is exploratory or not planned; the [roadmap](https://github.com/kentonium3/rrule-go/blob/main/ROADMAP.md) describes the milestones. An [interactive version](https://kentonium3.github.io/rrule-go/) adds filters and coverage counts.

Compared: RFC 5545, python-dateutil 4.0.0 and rrule-go v1.11.1, checked on 2026-12-08. Changes after rrule-go v1.11.1 are not reflected until the next check. The inputs used are in [tools/features/probe](../tools/features/probe/).

## Gaps in rrule-go by milestone

- **[1.12.0: Calendar-text interoperability](https://github.com/kentonium3/rrule-go/milestone/6):** Leap second BYSECOND=60 (design decision pending); Case-insensitive names and values; Ignore BYHOUR, BYMINUTE, BYSECOND with a DATE DTSTART (design decision pending); Quoted TZID parameter; TZID Go or Python cannot load; RDATE and EXDATE as DATE; Folded lines and CRLF; Ignore unknown parameters; Write a whole set as text that parses back.
- **[1.13.0: Everyday query and copy APIs](https://github.com/kentonium3/rrule-go/milestone/7):** Next N occurrences after a time; Count occurrences; Membership test; Copy a rule with changes.
- **[2.0.0: Composition and larger extensions](https://github.com/kentonium3/rrule-go/milestone/3):** Several RRULEs in one set (needs design); EXRULE (needs design); Result caching (needs design); RSCALE and SKIP (needs design).
- **Exploratory: listed on the roadmap for feedback, not scheduled:** VTIMEZONE definitions; Calendar arithmetic; Gap and fold helpers; Standalone Easter dates; Free-form date parsing.
- **Not planned: no milestone covers these:** RDATE as PERIOD; Index access.

## Where rrule-go goes further than python-dateutil

- Reject COUNT with UNTIL. python-dateutil: Accepted with a deprecation warning.
- Reject forbidden combinations. python-dateutil: Accepted silently.
- UNTIL type matches DTSTART. python-dateutil: UTC against floating is checked; DATE against DATE-TIME is not.
- Year 0 to 9999. python-dateutil: Years 1 to 9999 (Python datetime).
- Times in a daylight-saving gap. python-dateutil: Daily and longer rules give the instant the erratum requires, written as a wall time that does not exist (02\:30-05\:00). An HOURLY rule across the gap returns 07\:00 UTC twice.

## Recurrence rule parts (RFC 5545 §3.3.10)

| Feature | RFC 5545 | python-dateutil | rrule-go | Planned |
| --- | --- | --- | --- | --- |
| FREQ\: all seven frequencies<br>SECONDLY through YEARLY | Required | Yes | Yes |  |
| INTERVAL, COUNT, UNTIL | Required | Yes | Yes |  |
| BY\* parts<br>BYSECOND, BYMINUTE, BYHOUR, BYDAY with ordinals, BYMONTHDAY, BYYEARDAY, BYWEEKNO, BYMONTH, including negatives | Required | Yes | Yes |  |
| BYSETPOS and WKST | Required | Yes | Yes |  |
| Skip invalid dates<br>Feb 30 and similar are skipped, not moved | Required | Yes | Yes |  |
| Leap second BYSECOND=60 | Allowed | No: Parsing accepts it; iteration fails (second must be in 0..59) | No: Parser accepts it; NewRRule rejects it | [1.12.0](https://github.com/kentonium3/rrule-go/milestone/6), design decision pending |
| Reject COUNT with UNTIL | Must not occur together | Partial: Accepted with a deprecation warning | Yes: Rejected by default; Parser{Lenient\:true} accepts |  |
| Reject forbidden combinations<br>BYWEEKNO outside YEARLY, numbered BYDAY in WEEKLY, BYMONTHDAY in WEEKLY, INTERVAL=0 | Must not occur | No: Accepted silently | Yes: Rejected since v1.11.0, with the RFC reason |  |
| UNTIL type matches DTSTART<br>DATE vs DATE-TIME, UTC vs floating | Required | Partial: UTC against floating is checked; DATE against DATE-TIME is not | Yes: Checked since v1.9.0 |  |
| Case-insensitive names and values<br>freq=daily | Required (ABNF strings are case-insensitive) | Yes | No: Rejected\: unknown RRULE property | [1.12.0](https://github.com/kentonium3/rrule-go/milestone/6) |
| Year 0 to 9999 | Four-digit years | Partial: Years 1 to 9999 (Python datetime) | Yes: Since v1.11.1 |  |

## Start date and time zones

| Feature | RFC 5545 | python-dateutil | rrule-go | Planned |
| --- | --- | --- | --- | --- |
| DTSTART as UTC, floating or TZID | Required | Yes | Yes |  |
| DTSTART as a DATE value | Required | Yes | Yes |  |
| Ignore BYHOUR, BYMINUTE, BYSECOND with a DATE DTSTART | Required | No: Honoured\: gives 09\:00 | No: Honoured\: gives 09\:00 UTC | [1.12.0](https://github.com/kentonium3/rrule-go/milestone/6), design decision pending |
| Times in a daylight-saving gap<br>Erratum 4271\: use the offset before the gap | Required | Partial: Daily and longer rules give the instant the erratum requires, written as a wall time that does not exist (02\:30-05\:00). An HOURLY rule across the gap returns 07\:00 UTC twice | Yes: Since v1.10.0; sub-daily rules step in elapsed time |  |
| Quoted TZID parameter<br>TZID="America/New\_York" | Allowed | Partial: The zone is dropped; times come back without a zone | No: Error\: unknown time zone | [1.12.0](https://github.com/kentonium3/rrule-go/milestone/6) |
| TZID Go or Python cannot load<br>Windows names such as Eastern Standard Time | Refers to a VTIMEZONE | Partial: tzids mapping argument; names containing spaces, such as Windows names, fail to parse | No: No resolver hook | [1.12.0](https://github.com/kentonium3/rrule-go/milestone/6) |
| VTIMEZONE definitions | Required in a full iCalendar object | Yes: tz.tzical parses it; pass its zones to rrulestr with tzids | No | Exploratory |

## Rule sets\: RDATE, EXDATE, several rules (§3.8.5)

| Feature | RFC 5545 | python-dateutil | rrule-go | Planned |
| --- | --- | --- | --- | --- |
| RDATE and EXDATE as DATE-TIME | Required | Yes | Yes |  |
| RDATE and EXDATE as DATE<br>VALUE=DATE | Required | Partial: RDATE with VALUE=DATE is rejected; EXDATE with VALUE=DATE is read as midnight | Partial: Read as midnight; written back as DATE-TIME | [1.12.0](https://github.com/kentonium3/rrule-go/milestone/6) |
| RDATE as PERIOD<br>VALUE=PERIOD | Required | No | No | Not planned |
| Several RRULEs in one set | Undefined (SHOULD NOT) | Yes: Union of all rules | No: Last rule wins | [2.0.0](https://github.com/kentonium3/rrule-go/milestone/3), needs design |
| EXRULE | Removed in 5545 (was in RFC 2445) | Yes: Evaluated | No: Parsed, then ignored | [2.0.0](https://github.com/kentonium3/rrule-go/milestone/3), needs design |

## Calendar text

| Feature | RFC 5545 | python-dateutil | rrule-go | Planned |
| --- | --- | --- | --- | --- |
| Folded lines and CRLF<br>§3.1 content lines | Required | Yes: unfold=True; CRLF accepted | No: CRLF and folds rejected | [1.12.0](https://github.com/kentonium3/rrule-go/milestone/6) |
| Ignore unknown parameters<br>DTSTART;X-FOO=1\:… | Must ignore | No: Error\: unsupported parm | No: Error\: unsupported parameter | [1.12.0](https://github.com/kentonium3/rrule-go/milestone/6) |
| Write a rule as text | — | Yes: str(rrule) | Yes: String() |  |
| Write a whole set as text that parses back | — | No: rruleset has no text form | Partial: Set.String(); DATE EXDATE becomes DATE-TIME | [1.12.0](https://github.com/kentonium3/rrule-go/milestone/6) |

## Querying (library API, not in the RFC)

| Feature | RFC 5545 | python-dateutil | rrule-go | Planned |
| --- | --- | --- | --- | --- |
| Lazy iteration | — | Yes | Yes: Iterator() |  |
| All, between, before, after with an inclusive flag | — | Yes | Yes |  |
| Next N occurrences after a time | — | Yes: xafter(dt, count, inc) | No: Restart the iterator | [1.13.0](https://github.com/kentonium3/rrule-go/milestone/7) |
| Count occurrences | — | Yes: count() | No: len(All()) | [1.13.0](https://github.com/kentonium3/rrule-go/milestone/7) |
| Membership test<br>Is this time an occurrence? | — | Yes: dt in rule | No | [1.13.0](https://github.com/kentonium3/rrule-go/milestone/7) |
| Copy a rule with changes | — | Yes: replace(\*\*kwargs) | No: Rebuild from options | [1.13.0](https://github.com/kentonium3/rrule-go/milestone/7) |
| Index access<br>r\[n\], slices | — | Yes | No | Not planned |
| Result caching | — | Yes: cache=True | No: Every query iterates from the start | [2.0.0](https://github.com/kentonium3/rrule-go/milestone/3), needs design |
| Concurrent iteration of one value | — | Yes: Iteration keeps its state per iterator; the optional cache is guarded by a lock (from source, not run) | Yes: Race-free since v1.11.1 |  |

## Extensions and utilities beyond RFC 5545

| Feature | RFC 5545 | python-dateutil | rrule-go | Planned |
| --- | --- | --- | --- | --- |
| BYEASTER | Extension | Yes | Yes |  |
| RSCALE and SKIP<br>RFC 7529\: move a 31st to the end of short months | RFC 7529 | No | No | [2.0.0](https://github.com/kentonium3/rrule-go/milestone/3), needs design |
| Calendar arithmetic<br>relativedelta | — | Yes: dateutil.relativedelta | No | Exploratory |
| Gap and fold helpers<br>Does this wall time exist, or occur twice? | — | Yes: tz.datetime\_exists, datetime\_ambiguous, resolve\_imaginary | No | Exploratory |
| Standalone Easter dates<br>Western, Orthodox, Julian | — | Yes: dateutil.easter | Partial: Used only inside BYEASTER | Exploratory |
| Free-form date parsing | — | Yes: dateutil.parser | No: RFC 5545 forms only | Exploratory |
