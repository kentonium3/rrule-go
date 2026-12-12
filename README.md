> **This is a maintained fork of [teambition/rrule-go](https://github.com/teambition/rrule-go).**
> The original project is no longer maintained. This is a modified copy with Go 1.16 support.
> Since v1.9.0 the module path is `github.com/kentonium3/rrule-go`.
> Existing callers must change imports, and external positional `ROption` literals must use
> keyed fields. See [MIGRATION.md](MIGRATION.md) before upgrading.
>
> [RFC 5545](https://www.rfc-editor.org/rfc/rfc5545) is the reference for how rules behave. Where
> the original code or python-dateutil differs from it, this fork follows the RFC.

## Changes in v1.12.1

A patch release with two fixes to v1.12.0's parsing. Names and values fold ASCII
letters only, as RFC 5545 requires, so `FREQ=DAıLY` (with a dotless `ı`) is no
longer read as `FREQ=DAILY`. An RRULE line without a colon, such as
`RRULE;FREQ=DAILY`, is rejected again by the single-rule functions, and by default
set parsing as non-conforming; `Parser{Lenient: true}` still reads it in set text.
See the [changelog](CHANGELOG.md#1121---2026-12-12) and the
[migration guide](MIGRATION.md#v1121-case-folding-and-rrule-lines-without-a-colon).

[v1.12.1 is released](https://github.com/kentonium3/rrule-go/releases/tag/v1.12.1).

## Changes in v1.12.0

Rule and set text is read as calendar applications export it: CRLF line endings,
folded lines, case-insensitive names and values, ignored unknown parameters and
quoted TZID values. A new `Parser.Resolver` maps TZID names Go cannot load, such as
Windows zone names, to a location. RDATE and EXDATE values read as DATE without a
TZID are written back as DATE (an RDATE only while its zone matches the DTSTART's),
and such a DATE EXDATE excludes every occurrence on its date. As RFC 5545 requires, BYHOUR,
BYMINUTE and BYSECOND are ignored with a DATE DTSTART, and `BYSECOND=60` is
accepted. These three rules apply in lenient parsing too. Write
`Parser{Lenient: true}`, not `Parser{true}`. See the
[changelog](CHANGELOG.md#1120---2026-12-12), [Calendar text](docs/usage.md#calendar-text)
and the [migration guide](MIGRATION.md#v1120-calendar-text).

[v1.12.0 is released](https://github.com/kentonium3/rrule-go/releases/tag/v1.12.0).

## Changes in v1.11.1

A patch release with two fixes. A rule whose DTSTART is in year 0 no longer panics
(MONTHLY, WEEKLY) or skips year 0 (YEARLY). Iterating one `RRule` or `Set` from
several goroutines at once is no longer a data race, and iterating a set no longer
reorders its RDATE and EXDATE lists. See the [changelog](CHANGELOG.md#1111---2026-12-07)
and [Concurrency](docs/usage.md#concurrency).

[v1.11.1 is released](https://github.com/kentonium3/rrule-go/releases/tag/v1.11.1).

## Changes in v1.11.0

Parsing now rejects rule text that [RFC 5545 section 3.3.10](https://www.rfc-editor.org/rfc/rfc5545#section-3.3.10)
forbids, such as `FREQ=WEEKLY;BYMONTHDAY=5`, `COUNT=0`, COUNT together with UNTIL, or
a rule part written twice. Each error names the part, its value and the reason, and
wraps `ErrNonConformingRule`. Applications with stored rules can use
`Parser{Lenient: true}`, which accepts and evaluates exactly what v1.10.0 did, then
migrate them. Rule-set errors now name the failing RRULE line and include its cause.
See the [changelog](CHANGELOG.md#1110---2026-12-07) and the
[migration guide](MIGRATION.md#v1110-parsing-rejects-non-conforming-rules).

[v1.11.0 is released](https://github.com/kentonium3/rrule-go/releases/tag/v1.11.0).

## Changes in v1.10.0

A generated time that falls in a daylight-saving gap now produces an occurrence,
as [RFC 5545 Erratum 4271](https://www.rfc-editor.org/errata/eid4271) requires. It
uses the UTC offset from before the gap (daily 02:30 in New York becomes 03:30 EDT
on the spring-forward day) and counts toward COUNT and BYSETPOS. v1.9.0 skipped
these times, so COUNT-bounded series that cross a spring-forward transition can now
end one occurrence earlier. See the [changelog](CHANGELOG.md#1100---2026-12-07).

[v1.10.0 is released](https://github.com/kentonium3/rrule-go/releases/tag/v1.10.0).

## Changes in v1.9.0

Generated daylight-saving gap times were skipped before COUNT and BYSETPOS (v1.10.0
counts them instead), and folds choose the first occurrence. Parsed floating and DATE values retain their
forms; explicit DTSTART/UNTIL pairs are validated. Repeated time selectors no
longer duplicate occurrences. The [changelog](CHANGELOG.md) describes the behavior
changes and credits, and the [migration guide](MIGRATION.md) covers imports,
replacements, keyed `ROption` literals and parsing compatibility.

[v1.9.0 is released](https://github.com/kentonium3/rrule-go/releases/tag/v1.9.0).

## Fixes released in v1.8.3

- **Panics on accepted rules.** BYDAY ordinals outside the month, BYEASTER offsets outside the year,
  and very large INTERVAL values could make the iterator panic with "index out of range". They now
  either yield no occurrence for the impossible parts or stop safely.
- **A hang.** HOURLY, MINUTELY and SECONDLY rules whose BYHOUR, BYMINUTE or BYSECOND values can't be
  reached from DTSTART at the given INTERVAL looped forever. They now finish with no occurrence.
- **Long scans with UNTIL (UTC only).** When DTSTART is in UTC, a rule that never matches now stops
  at UNTIL instead of scanning to the year 9999. Other locations behave as before.

The v1.8.3 fixes preserve occurrences for rules that worked before that release.
They come with regression tests and a fuzz test.

See [CHANGELOG.md](CHANGELOG.md) for released and unreleased changes.

## Roadmap

See [ROADMAP.md](ROADMAP.md) for project priorities, sequencing, and the distinction
between RFC 5545 behavior and useful scheduling extensions. The
[feature comparison](docs/features.md) shows, feature by feature, what rrule-go supports
next to RFC 5545 and python-dateutil, and which milestone covers each gap; an
[interactive version](https://kentonium3.github.io/rrule-go/) adds filters.

## Maintainer and help wanted

This fork is maintained by [Kent Gale (@kentonium3)](https://github.com/kentonium3).

**Co-maintainer wanted.** Kent is looking for an experienced Go developer to help
share ongoing maintenance: reviewing changes, investigating bugs, improving tests,
and shaping releases. Experience with recurrence rules, calendar standards, or
timezones would be especially useful.

**Issue-triage contributors are welcome, too.** If a full co-maintainer role is
more than you want to take on, help reproducing reports, reducing test cases,
identifying duplicates, clarifying expected behavior, and proposing labels or
milestones would be valuable. This can be a smaller, focused contribution;
responsibilities and repository access can be agreed individually.

To express interest in either role, [open an issue](https://github.com/kentonium3/rrule-go/issues/new)
with a short introduction, your relevant experience, and the kind of help you
would like to offer. Small contributions are welcome.

## Using it

Since v1.9.0, import `github.com/kentonium3/rrule-go` (package name `rrule`).
Install the latest release:

```bash
go get github.com/kentonium3/rrule-go@v1.12.1
go mod tidy
```

Existing users must follow [MIGRATION.md](MIGRATION.md) before removing old-path
replacements. Consumers staying on v1.8.3 can retain the older arrangement:

```bash
go mod edit -replace github.com/teambition/rrule-go=github.com/kentonium3/rrule-go@v1.8.3
go mod tidy
```

That v1.8.3 arrangement uses imports of `github.com/teambition/rrule-go`.

Report problems in this repository's issues. Licensed under MIT, as the original (© Teambition).

---

# rrule-go

Go library for working with recurrence rules for calendar dates.

[![CI](https://github.com/kentonium3/rrule-go/actions/workflows/ci.yml/badge.svg)](https://github.com/kentonium3/rrule-go/actions/workflows/ci.yml)
[![CodeQL](https://github.com/kentonium3/rrule-go/actions/workflows/codeql.yml/badge.svg)](https://github.com/kentonium3/rrule-go/actions/workflows/codeql.yml)
[![License](https://img.shields.io/badge/license-mit-blue.svg?style=flat-square)](https://github.com/kentonium3/rrule-go/blob/main/LICENSE)
[![Go Reference](https://pkg.go.dev/badge/github.com/kentonium3/rrule-go.svg)](https://pkg.go.dev/github.com/kentonium3/rrule-go)

The rrule module implements the recurrence rules of the iCalendar standard,
[RFC 5545](https://www.rfc-editor.org/rfc/rfc5545). It began as a partial port of the rrule module from
the excellent [python-dateutil](https://github.com/dateutil/dateutil) library.

## Documentation

- [Documentation index](docs/README.md): guides by task.
- [Usage and examples](docs/usage.md): rule construction, parsing, sets and queries.
- [Feature comparison](docs/features.md): RFC 5545, python-dateutil and rrule-go side by side, with the milestone for each gap.
- [Time zones](docs/timezones.md): DTSTART/UNTIL forms, gaps, folds and serialization.
- [Design](docs/design.md) and [limitations](docs/limitations.md): contributor map and supported boundaries.
- [Migration](MIGRATION.md) and [changelog](CHANGELOG.md): upgrades and release history.

## Demo

The full demonstrations moved to the [usage guide](docs/usage.md#demonstrations).
Existing section links remain below for compatibility.

### rrule.RRule

[Rule construction and queries](docs/usage.md#rrulerrule).

### rrule.Set

[Rule sets and explicit dates](docs/usage.md#rruleset).

### rrule.StrToRRule

[Parsing a rule](docs/usage.md#rrulestrtorrule).

### rrule.StrToRRuleSet

[Parsing a rule set](docs/usage.md#rrulestrtorruleset).

## License

rrule-go is licensed under the [MIT](LICENSE) license.
Copyright &copy; 2017-2023 [Teambition](https://www.teambition.com).
