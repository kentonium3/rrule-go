# Feature comparison probes

These programs check the rows of [`docs/features.json`](../../../docs/features.json). Re-run both before changing the `checked` date there, and update any row whose result has changed.

```sh
# rrule-go: the module in this checkout
go run ./tools/features/probe/probe.go
go doc -all .                     # confirms which API rows exist

# python-dateutil: the version named in docs/features.json
python3 -m venv .venv
./.venv/bin/pip install python-dateutil==4.0.0
./.venv/bin/python -I tools/features/probe/probe.py
```

Rule-behaviour rows run the same input through both libraries. API rows call the dateutil API, or confirm in `go doc -all .` that rrule-go has no such identifier. A row concluded from source, not by running code, has `"basis": "source"` in the data.

Most probes have the same name and input in both programs. Where the names differ, the table gives them as `Go / Python`; a probe present in only one program is marked.

| Row | Probe |
| --- | --- |
| FREQ: all seven frequencies | all frequencies |
| INTERVAL, COUNT, UNTIL | interval until, between |
| BY* parts | byweekno, byyearday-neg (Go), bysetpos, wkst |
| BYSETPOS and WKST | bysetpos, wkst |
| Skip invalid dates | feb30 / feb30 monthly |
| Leap second BYSECOND=60 | bysecond60 parse, bysecond60 |
| Reject COUNT with UNTIL | count+until, count+until lenient, count+until warning |
| Reject forbidden combinations | byweekno+monthly, byday ordinal weekly, bymonthday+weekly, interval0 / interval 0 |
| UNTIL type matches DTSTART | until DATE / until DATE vs DT, until floating vs UTC, until UTC vs floating |
| Case-insensitive names and values | lowercase |
| Year 0 to 9999 | year0 |
| DTSTART as UTC, floating or TZID | tzid |
| DTSTART as a DATE value | dtstart DATE byhour / dtstart DATE |
| Ignore BYHOUR, BYMINUTE, BYSECOND with a DATE DTSTART | dtstart DATE byhour / dtstart DATE |
| Times in a daylight-saving gap | dst gap daily, dst hourly (Python prints UTC), utc instants for dst probes (Go) |
| Quoted TZID parameter | tzid quoted / quoted tzid |
| TZID Go or Python cannot load | tzids, tzids resolver (Go), tzid windows |
| VTIMEZONE definitions | vtimezone (Python); rrule-go has no VTIMEZONE input in go doc |
| RDATE and EXDATE as DATE-TIME | set string, exrule |
| RDATE and EXDATE as DATE | date dtstart rdate DATE, date dtstart exdate DATE, set string DATE roundtrip (Go) |
| RDATE as PERIOD | rdate PERIOD |
| Several RRULEs in one set | multi rrule |
| EXRULE | exrule |
| Folded lines and CRLF | folded, crlf only |
| Ignore unknown parameters | ignored param |
| Write a rule as text | str (Python); String() in go doc |
| Write a whole set as text that parses back | set string, set string DATE roundtrip, set str / rruleset str |
| Lazy iteration | API: rrule iterator, Iterator() in go doc |
| All, between, before, after with an inclusive flag | between; API listing |
| Next N occurrences after a time | xafter |
| Count occurrences | count() |
| Membership test | contains |
| Copy a rule with changes | replace |
| Index access | getitem |
| Result caching | count() uses cache=True; Go has no cache option in go doc |
| Concurrent iteration of one value | Python: read from source (rrulebase._iter_cached and its lock). Go: TestConcurrentIteration under -race |
| Stop an evaluation in progress | Python: read from source (between, before and after loop over the iterator with no stop hook). Go: no context or stop variants in go doc |
| BYEASTER | byeaster |
| RSCALE and SKIP | rscale / rscale skip |
| Calendar arithmetic | relativedelta |
| Gap and fold helpers | tz helpers |
| Standalone Easter dates | easter methods; Go keeps easter() unexported |
| Free-form date parsing | parser; Go parses only RFC 5545 forms |
