> **This is a maintained fork of [teambition/rrule-go](https://github.com/teambition/rrule-go).**
> The original project is no longer maintained. This is a modified copy with Go 1.16 support.
> Since v1.9.0 the module path is `github.com/kentonium3/rrule-go`.
> Existing callers must change imports, and external positional `ROption` literals must use
> keyed fields. See [MIGRATION.md](MIGRATION.md) before upgrading.
>
> [RFC 5545](https://www.rfc-editor.org/rfc/rfc5545) is the reference for how rules behave. Where
> the original code or python-dateutil differs from it, this fork follows the RFC.

## Releases

Each release's changes are in [CHANGELOG.md](CHANGELOG.md), including what is merged but not yet
released, and in the [GitHub releases](https://github.com/kentonium3/rrule-go/releases). Upgrade
steps are in [MIGRATION.md](MIGRATION.md).

## Roadmap

See the [roadmap](https://kentonium3.github.io/rrule-go/roadmap.html) for project priorities,
sequencing, and the distinction between RFC 5545 behavior and useful scheduling extensions.
[ROADMAP.md](ROADMAP.md) is the plain-text copy in the repository. The
[feature comparison](https://kentonium3.github.io/rrule-go/) shows, feature by feature, what rrule-go supports
next to RFC 5545 and python-dateutil, and which milestone covers each gap. A
[plain-text copy](docs/features.md) is in the repository.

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
go get github.com/kentonium3/rrule-go@latest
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
- [Feature comparison](https://kentonium3.github.io/rrule-go/) ([plain text](docs/features.md)): RFC 5545, python-dateutil and rrule-go side by side, with the milestone for each gap.
- [Roadmap](https://kentonium3.github.io/rrule-go/roadmap.html) ([plain text](ROADMAP.md)): milestones, design-first items and how work is chosen.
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
