# rrule-go

[![CI](https://github.com/kentonium3/rrule-go/actions/workflows/ci.yml/badge.svg)](https://github.com/kentonium3/rrule-go/actions/workflows/ci.yml)
[![CodeQL](https://github.com/kentonium3/rrule-go/actions/workflows/codeql.yml/badge.svg)](https://github.com/kentonium3/rrule-go/actions/workflows/codeql.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/kentonium3/rrule-go.svg)](https://pkg.go.dev/github.com/kentonium3/rrule-go)
[![License](https://img.shields.io/badge/license-mit-blue.svg?style=flat-square)](LICENSE)

A Go library for calendar recurrence rules: it computes the occurrences of iCalendar
[RFC 5545](https://www.rfc-editor.org/rfc/rfc5545) RRULE, RDATE and EXDATE, and reads the
time zones (VTIMEZONE) calendars export with them.

rrule-go is the maintained continuation of [teambition/rrule-go](https://github.com/teambition/rrule-go),
which is no longer maintained. Its API follows the rrule module of
[python-dateutil](https://github.com/dateutil/dateutil); where python-dateutil differs from
RFC 5545, rrule-go follows the RFC.

**Contents:** [Features](#features) · [Install](#install) · [Quick start](#quick-start) ·
[Documentation](#documentation) · [Coming from teambition/rrule-go](#coming-from-teambitionrrule-go) ·
[Roadmap](#roadmap) · [Help wanted](#help-wanted) · [License](#license)

## Features

- **The whole of RFC 5545 recurrence.** Every frequency and BY rule part, COUNT, UNTIL, WKST and
  BYSETPOS, plus RDATE (DATE, DATE-TIME and PERIOD values) and EXDATE. The
  [feature comparison](https://kentonium3.github.io/rrule-go/) shows each feature next to
  RFC 5545 and python-dateutil.
- **Reads calendar text as applications export it.** Folded content lines, parameters, quoted
  TZIDs and whole VEVENT components. A VTIMEZONE in the text defines its TZID, so zones Go
  cannot load, such as Windows zone names, still work; `Parser.Resolver` maps any other name.
- **Correct across daylight-saving changes.** A time in a spring-forward gap and a repeated time
  in a fall-back fold resolve as RFC 5545 requires. Floating, UTC and zoned times keep their
  form, and `String()` writes text that parses back to the same schedule.
- **Clear errors on bad rules.** Parsing rejects what the RFC forbids and says what to change.
  `Parser{Lenient: true}` still loads rules stored under older, looser parsing.
- **Safe on untrusted input.** Rules the parser accepts don't panic or loop forever, iterating
  a dense rule doesn't build a whole period in memory, and `IteratorContext` and `BetweenContext` stop a long search when a context is
  cancelled. The parser and iterator are fuzz-tested.
- **The queries you need.** `All`, `Between`, `Before`, `After`, `AfterN`, `Count`, `Contains`
  and a lazy `Iterator`. `Between`, `After`, `AfterN` and `Contains` start near the queried
  time, so a query years after DTSTART costs about the same as one near it.
- **Easy to adopt.** Standard library only, Go 1.16 or later, safe to iterate from many
  goroutines, and `Clone` copies a rule or set without shared state.

## Install

```bash
go get github.com/kentonium3/rrule-go@latest
```

The package name is `rrule`.

## Quick start

```go
package main

import (
	"fmt"
	"time"

	"github.com/kentonium3/rrule-go"
)

func main() {
	// Tuesdays and Thursdays at 9:00 New York time, five times, skipping December 24.
	set, err := rrule.StrToRRuleSet(`DTSTART;TZID=America/New_York:20261222T090000
RRULE:FREQ=WEEKLY;BYDAY=TU,TH;COUNT=5
EXDATE;TZID=America/New_York:20261224T090000`)
	if err != nil {
		panic(err)
	}

	for _, t := range set.All() {
		fmt.Println(t.Format("Mon 2006-01-02 15:04 MST"))
	}
	// Tue 2026-12-22 09:00 EST
	// Tue 2026-12-29 09:00 EST
	// Thu 2026-12-31 09:00 EST
	// Tue 2027-01-05 09:00 EST

	next := set.After(time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC), false)
	fmt.Println(next.Format(time.RFC3339))
	// 2026-12-31T09:00:00-05:00
}
```

COUNT counts the rule's occurrences before EXDATE removes any, so five become four here.
Rules can also be built in code with `rrule.NewRRule(rrule.ROption{...})`. The
[usage guide](docs/usage.md) and the [runnable examples](https://pkg.go.dev/github.com/kentonium3/rrule-go#pkg-examples)
on pkg.go.dev cover the rest.

## Documentation

| To | Read |
|---|---|
| Build, parse and query rules and sets | [Usage guide](docs/usage.md) |
| Look up a function or type | [API reference](https://pkg.go.dev/github.com/kentonium3/rrule-go) |
| Handle time zones, daylight saving and DATE values | [Time zones](docs/timezones.md) |
| Check what is not supported, and what queries cost | [Limitations](docs/limitations.md) |
| Compare with RFC 5545 and python-dateutil | [Feature comparison](https://kentonium3.github.io/rrule-go/) ([plain text](docs/features.md)) |
| See what changed in each release | [Changelog](CHANGELOG.md) and [releases](https://github.com/kentonium3/rrule-go/releases) |
| Upgrade from an earlier version | [Migration guide](MIGRATION.md) |
| Contribute or find your way around the code | [Contributing](CONTRIBUTING.md) and [design notes](docs/design.md) |
| Report a security problem | [Security policy](SECURITY.md) |

## Coming from teambition/rrule-go

Change imports from `github.com/teambition/rrule-go` to `github.com/kentonium3/rrule-go`, and
write `ROption` literals with field names. [MIGRATION.md](MIGRATION.md) lists every step,
including the behavior changes since teambition's last release.

## Roadmap

rrule-go now implements all of RFC 5545 recurrence, which was its first goal. Version 2 is
proposed next, in this order:

| Release | Theme | What it adds |
|---|---|---|
| 2.0 | A modern API | Several rules and recurring exclusions (EXRULE) in one schedule, `for … range` iteration, clearer "no occurrence" results, and errors that say what is wrong, where, and how to fix it; Go 1.23 or later |
| 2.1 | Storing schedules | Text and JSON encoding of rules and sets |
| 2.2 | Events with a length | Durations, and queries for events that overlap a window or are in progress |
| 2.3 | Looking backward | The last N occurrences before a time, and reverse iteration |
| 2.4 | Editing a series | Splitting a series for "this and following events" edits |
| 2.5 | Missing dates | RFC 7529 `RSCALE` and `SKIP`, to move an occurrence on a date such as February 30 |

The order can change with feedback: to argue for an item, or propose another,
[open an issue](https://github.com/kentonium3/rrule-go/issues) with a concrete schedule. Version 1
keeps Go 1.16 and gets bug and security fixes for 12 months after 2.0 is released. The
[roadmap](https://kentonium3.github.io/rrule-go/roadmap.html) ([plain text](ROADMAP.md)) has the
details.

## Help wanted

rrule-go is maintained by [Kent Gale (@kentonium3)](https://github.com/kentonium3), who is
looking for a **co-maintainer**: an experienced Go developer to share reviews, bug
investigation, tests and releases. Experience with recurrence rules, calendar standards or
time zones would help.

Smaller help is welcome too: reproducing reports, reducing test cases, finding duplicates and
clarifying expected behavior. To offer either,
[open an issue](https://github.com/kentonium3/rrule-go/issues/new) with a short introduction
and the kind of help you'd like to give. See [CONTRIBUTING.md](CONTRIBUTING.md) for pull
requests.

## License

MIT, as the original. See [LICENSE](LICENSE). Copyright &copy; 2017-2023
[Teambition](https://www.teambition.com).
