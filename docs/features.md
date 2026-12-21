<!-- Generated from docs/features.json by `go run ./tools/features generate`. Edit the JSON, not this file. -->

# Feature comparison

How rrule-go compares with RFC 5545 and python-dateutil 4.0.0, feature by feature. rrule-go began as a partial port of the rrule module from python-dateutil, the popular Python library, so dateutil shows what many users expect; RFC 5545 remains the authority on behavior. Each rrule-go gap names its milestone, or says it is exploratory or not planned; the [roadmap](https://github.com/kentonium3/rrule-go/blob/main/ROADMAP.md) describes the milestones. An [interactive version](https://kentonium3.github.io/rrule-go/) adds filters and coverage counts.

Compared: RFC 5545, python-dateutil 4.0.0 and rrule-go v1.15.0, checked on 2026-12-20. Changes after rrule-go v1.15.0 are not reflected until the next check. The inputs used are in [tools/features/probe](../tools/features/probe/).

## Gaps in rrule-go by milestone

- **[2.0.0: A modern API and several rules in one schedule](https://github.com/kentonium3/rrule-go/milestone/3):** Several RRULEs in one set (an explicit extension in the v2 Set); EXRULE (an explicit extension in the v2 Set).
- **[2.1.0: Storing schedules](https://github.com/kentonium3/rrule-go/milestone/11):** Standard text and JSON encoding.
- **[2.2.0: Events with a length](https://github.com/kentonium3/rrule-go/milestone/12):** Occurrences with a duration; Gap and fold helpers.
- **[2.3.0: Looking backward](https://github.com/kentonium3/rrule-go/milestone/13):** Last N occurrences before a time.
- **[2.4.0: Editing a series](https://github.com/kentonium3/rrule-go/milestone/14):** Splitting a series.
- **[2.5.0: Missing dates](https://github.com/kentonium3/rrule-go/milestone/10):** RSCALE and SKIP (Gregorian only).
- **Exploratory: listed on the roadmap for feedback, not scheduled:** Result caching (needs a benchmark study on realistic workloads first); Calendar arithmetic; Standalone Easter dates; Free-form date parsing.
- **Not planned: no milestone covers these:** Leap second BYSECOND=60 (a concrete need can reopen it); Index access.

## Where rrule-go goes further than python-dateutil

- Reject COUNT with UNTIL. python-dateutil: Accepted with a deprecation warning.
- Reject forbidden combinations. python-dateutil: Accepted silently.
- UNTIL type matches DTSTART. python-dateutil: UTC against floating is checked; DATE against DATE-TIME is not.
- Year 0 to 9999. python-dateutil: Years 1 to 9999 (Python datetime).
- Ignore BYHOUR, BYMINUTE, BYSECOND with a DATE DTSTART. python-dateutil: Honoured\: gives 09\:00.
- Times in a daylight-saving gap. python-dateutil: Daily and longer rules give the instant the erratum requires, written as a wall time that does not exist (02\:30-05\:00). An HOURLY rule across the gap returns 07\:00 UTC twice.
- Quoted TZID parameter. python-dateutil: The zone is dropped; times come back without a zone.
- TZID Go or Python cannot load. python-dateutil: tzids mapping argument; names containing spaces, such as Windows names, fail to parse.
- Rule lines inside calendar components. python-dateutil: rrulestr rejects BEGIN lines\: unsupported property\: BEGIN.
- RDATE and EXDATE as DATE. python-dateutil: RDATE with VALUE=DATE is rejected; EXDATE with VALUE=DATE is read as midnight.
- RDATE as PERIOD.
- Ignore unknown parameters. python-dateutil: Error\: unsupported parm.
- Write a whole set as text that parses back. python-dateutil: rruleset has no text form.
- Stop an evaluation in progress. python-dateutil: A caller can stop between yielded occurrences; between() and after() run to completion.

## Recurrence rule parts (RFC 5545 §3.3.10)

| Feature | RFC 5545 | python-dateutil | rrule-go | Planned |
| --- | --- | --- | --- | --- |
| FREQ\: all seven frequencies<br>SECONDLY through YEARLY | Required | Yes | Yes |  |
| INTERVAL, COUNT, UNTIL | Required | Yes | Yes |  |
| BY\* parts<br>BYSECOND, BYMINUTE, BYHOUR, BYDAY with ordinals, BYMONTHDAY, BYYEARDAY, BYWEEKNO, BYMONTH, including negatives | Required | Yes | Yes |  |
| BYSETPOS and WKST | Required | Yes | Yes |  |
| Skip invalid dates<br>Feb 30 and similar are skipped, not moved | Required | Yes | Yes |  |
| Leap second BYSECOND=60 | Allowed | No: Parsing accepts it; iteration fails (second must be in 0..59) | Partial: Accepted; second 60 never occurs, because Go time has no leap second | Not planned, a concrete need can reopen it |
| Reject COUNT with UNTIL | Must not occur together | Partial: Accepted with a deprecation warning | Yes: Rejected by default; Parser{Lenient\:true} accepts |  |
| Reject forbidden combinations<br>BYWEEKNO outside YEARLY, numbered BYDAY in WEEKLY, BYMONTHDAY in WEEKLY, INTERVAL=0 | Must not occur | No: Accepted silently | Yes: Rejected since v1.11.0, with the RFC reason |  |
| UNTIL type matches DTSTART<br>DATE vs DATE-TIME, UTC vs floating | Required | Partial: UTC against floating is checked; DATE against DATE-TIME is not | Yes: Checked since v1.9.0 |  |
| Case-insensitive names and values<br>freq=daily | Required (ABNF strings are case-insensitive) | Yes | Yes: ASCII letters only, as the RFC requires, since v1.12.1 |  |
| Year 0 to 9999 | Four-digit years | Partial: Years 1 to 9999 (Python datetime) | Yes: Since v1.11.1 |  |

## Start date and time zones

| Feature | RFC 5545 | python-dateutil | rrule-go | Planned |
| --- | --- | --- | --- | --- |
| DTSTART as UTC, floating or TZID | Required | Yes | Yes |  |
| DTSTART as a DATE value | Required | Yes | Yes |  |
| DTSTART that the rule does not match | Undefined (SHOULD be synchronized) | Yes: Not an occurrence unless the rule matches it | Yes: Not an occurrence unless the rule matches it, as in python-dateutil |  |
| Ignore BYHOUR, BYMINUTE, BYSECOND with a DATE DTSTART | Required | No: Honoured\: gives 09\:00 | Yes: Ignored\: gives midnight |  |
| Times in a daylight-saving gap<br>Erratum 4271\: use the offset before the gap | Required | Partial: Daily and longer rules give the instant the erratum requires, written as a wall time that does not exist (02\:30-05\:00). An HOURLY rule across the gap returns 07\:00 UTC twice | Yes: Since v1.10.0; sub-daily rules step in elapsed time |  |
| Quoted TZID parameter<br>TZID="America/New\_York" | Allowed | Partial: The zone is dropped; times come back without a zone | Yes |  |
| TZID Go or Python cannot load<br>Windows names such as Eastern Standard Time | Refers to a VTIMEZONE | Partial: tzids mapping argument; names containing spaces, such as Windows names, fail to parse | Yes: Parser.Resolver maps the name to a location; since v1.15.0 a VTIMEZONE in the text defines it |  |
| VTIMEZONE definitions | Required in a full iCalendar object | Yes: tz.tzical parses it; pass its zones to rrulestr with tzids | Yes: Since v1.15.0\: read from the parsed text, or by ParseVTimezone; zones with yearly observance rules, offsets within 24 hours of UTC and changes more than 72 hours apart |  |
| Rule lines inside calendar components<br>A VEVENT or VCALENDAR wrapper; VALARM and VTIMEZONE lines are not the event's | Required in a full iCalendar object | No: rrulestr rejects BEGIN lines\: unsupported property\: BEGIN | Yes: Since v1.15.0\: one event per text; mismatched components are an error in both modes |  |

## Rule sets\: RDATE, EXDATE, several rules (§3.8.5)

| Feature | RFC 5545 | python-dateutil | rrule-go | Planned |
| --- | --- | --- | --- | --- |
| RDATE and EXDATE as DATE-TIME | Required | Yes | Yes |  |
| RDATE and EXDATE as DATE<br>VALUE=DATE | Required | Partial: RDATE with VALUE=DATE is rejected; EXDATE with VALUE=DATE is read as midnight | Yes: Written back as DATE when read without a TZID (an RDATE only while its zone matches the DTSTART's); such a DATE EXDATE excludes its whole date |  |
| RDATE as PERIOD<br>VALUE=PERIOD | Required | No | Yes: Since v1.14.0\: the period's start is an occurrence |  |
| Several RRULEs in one set | Undefined (SHOULD NOT) | Yes: Union of all rules | No: Last rule wins | [2.0.0](https://github.com/kentonium3/rrule-go/milestone/3), an explicit extension in the v2 Set |
| EXRULE | Removed in 5545 (was in RFC 2445) | Yes: Evaluated | No: Parsed, then ignored | [2.0.0](https://github.com/kentonium3/rrule-go/milestone/3), an explicit extension in the v2 Set |
| Splitting a series<br>Edit this and following occurrences | RANGE=THISANDFUTURE (§3.2.13) | No | No: Applications adjust COUNT, UNTIL, RDATE and EXDATE by hand | [2.4.0](https://github.com/kentonium3/rrule-go/milestone/14) |

## Calendar text

| Feature | RFC 5545 | python-dateutil | rrule-go | Planned |
| --- | --- | --- | --- | --- |
| Folded lines and CRLF<br>§3.1 content lines | Required | Yes: unfold=True; CRLF accepted | Yes |  |
| Ignore unknown parameters<br>DTSTART;X-FOO=1\:… | Must ignore | No: Error\: unsupported parm | Yes |  |
| Write a rule as text | — | Yes: str(rrule) | Yes: String() |  |
| Write a whole set as text that parses back | — | No: rruleset has no text form | Yes: Set.String(); a parsed set with a DTSTART reads back with the same Parser and default location, apart from zones with no loadable name |  |

## Querying (library API, not in the RFC)

| Feature | RFC 5545 | python-dateutil | rrule-go | Planned |
| --- | --- | --- | --- | --- |
| Lazy iteration | — | Yes | Yes: Iterator() |  |
| All, between, before, after with an inclusive flag | — | Yes | Yes |  |
| Next N occurrences after a time | — | Yes: xafter(dt, count, inc) | Yes: AfterN(dt, n, inc) |  |
| Last N occurrences before a time<br>Reverse iteration | — | Partial: before() gives one; a negative index lists the whole rule (from source, not run) | Partial: Before() gives one | [2.3.0](https://github.com/kentonium3/rrule-go/milestone/13) |
| Count occurrences | — | Yes: count() | Yes: Count(); ErrUnbounded without COUNT or UNTIL |  |
| Membership test<br>Is this time an occurrence? | — | Yes: dt in rule | Yes: Contains(dt) |  |
| Copy a rule with changes | — | Yes: replace(\*\*kwargs) | Yes: Clone(), then edit OrigOptions and call NewRRule |  |
| Index access<br>r\[n\], slices | — | Yes | No | Not planned |
| Result caching | — | Yes: cache=True | No: No cache; eligible Between, After, AfterN and Contains queries start near the queried instant, and other queries start at DTSTART | Exploratory, needs a benchmark study on realistic workloads first |
| Concurrent iteration of one value | — | Yes: Iteration keeps its state per iterator; the optional cache is guarded by a lock (from source, not run) | Yes: Race-free since v1.11.1 |  |
| Stop an evaluation in progress<br>Cancel or time-box iteration and range queries | — | No: A caller can stop between yielded occurrences; between() and after() run to completion (from source, not run) | Yes: IteratorContext and BetweenContext take a context |  |
| Occurrences with a duration<br>Find events that overlap a window or are in progress | — | No: Occurrence starts only | No: Occurrence starts only; a VEVENT's DTEND and DURATION are read past | [2.2.0](https://github.com/kentonium3/rrule-go/milestone/12) |
| Standard text and JSON encoding<br>Store a rule or set as a field | — | Partial: str() of a single rule gives its RFC text; no JSON (from source, not run) | Partial: String() and the parse functions; no TextMarshaler or JSON | [2.1.0](https://github.com/kentonium3/rrule-go/milestone/11) |

## Extensions and utilities beyond RFC 5545

| Feature | RFC 5545 | python-dateutil | rrule-go | Planned |
| --- | --- | --- | --- | --- |
| BYEASTER | Extension | Yes | Yes |  |
| RSCALE and SKIP<br>RFC 7529\: move a 31st to the end of short months | RFC 7529 | No | No | [2.5.0](https://github.com/kentonium3/rrule-go/milestone/10), Gregorian only |
| Calendar arithmetic<br>relativedelta | — | Yes: dateutil.relativedelta | No | Exploratory |
| Gap and fold helpers<br>Does this wall time exist, or occur twice? | — | Yes: tz.datetime\_exists, datetime\_ambiguous, resolve\_imaginary | No | [2.2.0](https://github.com/kentonium3/rrule-go/milestone/12) |
| Standalone Easter dates<br>Western, Orthodox, Julian | — | Yes: dateutil.easter | Partial: Used only inside BYEASTER | Exploratory |
| Free-form date parsing | — | Yes: dateutil.parser | No: RFC 5545 forms only | Exploratory |
