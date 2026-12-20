# Migration guide

This guide covers releases that need action from consumers, newest first:
[v1.15.0 calendar components](#v1150-calendar-components-and-vtimezone), [v1.14.0 gap and fold times](#v1140-rdate-and-exdate-times-in-a-daylight-saving-gap-or-fold), [v1.12.0 calendar text](#v1120-calendar-text), the
[v1.11.0 parsing changes](#v1110-parsing-rejects-non-conforming-rules) and the
[v1.9.0 module path change](#v190-the-module-path-changes).

## v1.15.0: calendar components and VTIMEZONE

Text that holds BEGIN and END lines is now read by component, in both parsing
modes. The rule or set comes from one candidate component: bare properties, a
VEVENT, VTODO or VJOURNAL (optionally inside a VCALENDAR), or a VCALENDAR's own
properties. A VTIMEZONE in the text defines its TZID, ahead of
`time.LoadLocation` and `Parser.Resolver`. Text with no BEGIN or END line is
read exactly as before.

Check stored text if it:

- **has BEGIN and END lines that do not balance**, or an END that names another
  component. That is now an error starting `components:`, with
  `Parser{Lenient: true}` too. v1.14.0 ignored BEGIN and END lines. Remove the
  stray lines.
- **holds more than one event**, such as two VEVENTs, or bare DTSTART and RRULE
  lines beside a VEVENT. That is now an error. v1.14.0 read every rule line in
  the text as one set. Split the text into one text per event.
- **carries a VTIMEZONE that is malformed, over a limit or outside the
  supported zone profile**, or two VTIMEZONEs with one TZID. That is an error
  even when nothing uses the zone. Drop the VTIMEZONE if `time.LoadLocation` or
  your `Parser.Resolver` can supply its TZID.
- **defines a TZID that is also an IANA name**, such as `TZID:America/New_York`.
  The definition in the text now wins. Its occurrences can differ from the IANA
  zone's where the two disagree.

`Parser.RRule`, `StrToRRule` and the other rule entry points still accept only
DTSTART and RRULE lines, now inside the candidate component. Read a whole event
with `StrToRRuleSet` or `Parser.RRuleSet`.

## v1.14.0: RDATE and EXDATE times in a daylight-saving gap or fold

RDATE, EXDATE, `StrToDates` and `StrToDatesInLoc` date-times at a local time
that is skipped or repeated by a daylight-saving change now resolve as DTSTART
does, in both parsing modes. A skipped time uses the offset before the gap, so
New York `20260308T023000` is 07:30 UTC instead of 06:30 UTC. A repeated time is
its first occurrence, so Berlin `20261025T023000` is 00:30 UTC instead of 01:30
UTC.

Only stored values inside a gap or fold are affected. Parsing of UTC values,
DATE values, DTSTART and UNTIL is unchanged. Check them if you:

- **store RDATE or EXDATE values near a daylight-saving change.** An EXDATE
  meant to cancel the instance on that day now matches it. An RDATE moves to the
  corrected instant.
- **compare `String()` output.** A corrected gap value in a loaded zone is
  written from its new instant, so New York `20260308T023000` is written back as
  `20260308T033000`. It reads back to the same instant. A value at the second
  of two repeated local times, such as a time set in code, is
  written in UTC.

Rule-set text that lists `RDATE;VALUE=PERIOD` values, which v1.13.0 rejected,
now parses. No change is needed for that.

## v1.12.1: case folding and RRULE lines without a colon

Default set parsing now rejects an RRULE line with no colon before its value, such
as `RRULE;FREQ=DAILY;COUNT=2`, with an error that wraps `ErrNonConformingRule`.
Earlier versions read it as `RRULE:FREQ=DAILY;COUNT=2`. If you store such text,
fall back to `Parser{Lenient: true}` as described under v1.11.0, or rewrite it with
the colon. The single-rule functions reject it in both modes, as v1.11.1 did.

Names and values with the letters `ı` (U+0131) or `ſ` (U+017F) no longer read as
keywords. No calendar client writes them. An error that prints a rejected value
with other non-ASCII letters now shows them as written (`undefined frequency: é`
instead of `É`).

## v1.12.0: calendar text

Version v1.12.0 reads rule text as RFC 5545 content lines (see
[Calendar text](docs/usage.md#calendar-text)). Most applications need no change;
check these:

- **Unkeyed `Parser` literals no longer compile.** `Parser` has a new `Resolver`
  field, so `rrule.Parser{true}` fails to build. Write `rrule.Parser{Lenient: true}`.
- **Three RFC 5545 rules now apply in both modes, `Parser{Lenient: true}`
  included,** so some stored rules evaluate differently from v1.11.1:
  - with a DATE DTSTART, BYHOUR, BYMINUTE and BYSECOND have no effect: the rule
    evaluates as if they were absent (a DAILY rule gives each date at midnight
    instead of at the selected times);
  - in a set whose DTSTART has a time, a DATE EXDATE without a TZID excludes every
    occurrence on that date, not only midnight;
  - a line that starts with a space or tab continues the line before it, even a
    line the set parser ignores.
  To keep the old results, rewrite the stored text. For time parts, make
  DTSTART a date-time at midnight in the same location and keep the BY parts; a
  DATE UNTIL must then become a date-time too. With the `StrTo…` functions,
  which parse in UTC:

  ```text
  DTSTART;VALUE=DATE:20270101
  RRULE:FREQ=DAILY;BYHOUR=9,17;UNTIL=20270103
  ```

  becomes

  ```text
  DTSTART:20270101T000000Z
  RRULE:FREQ=DAILY;BYHOUR=9,17;UNTIL=20270103T000000Z
  ```

  which gives 09:00 and 17:00 on 1 and 2 January, as v1.11.1 did. For a DATE
  EXDATE, write the excluded instant as a date-time (`EXDATE:20260102T000000Z`);
  for an indented line, remove the indentation.
- **`Set.String()` writes DATE RDATE and EXDATE values as DATE.** Code that
  compares the text with a stored copy sees `RDATE;VALUE=DATE:20260110` where
  v1.11.1 wrote `RDATE:20260110T000000Z`.
- **Some error texts changed** for input that was already rejected: a `VALUE`
  other than DATE or DATE-TIME, and an unterminated quote. Do not match on error
  text.

## v1.11.0: parsing rejects non-conforming rules

Version v1.11.0 rejects rule text that RFC 5545 section 3.3.10 forbids and that
v1.10.0 accepted, such as `FREQ=WEEKLY;BYMONTHDAY=5`, `COUNT=0` or a rule part
written twice. The [changelog](CHANGELOG.md#unreleased) lists every rejected form.

### Who is affected

Applications that parse rule text they did not just write themselves: rules
stored in a database, received from other calendar software, or entered by users.
The `StrToROption`, `StrToROptionInLocation`, `StrToRRule`, `StrToRRuleSet`,
`StrSliceToRRuleSet` and `StrSliceToRRuleSetInLoc` functions all apply the new
checks. Rules built in code with `NewRRule` are not affected; nor is text that
default parsing still accepts, which parses and evaluates exactly as before.

### Fall back to lenient parsing for stored rules

`rrule.Parser{Lenient: true}` accepts every rule v1.10.0 accepted and evaluates it
as v1.10.0 did, apart from the three RFC 5545 rules listed under
[v1.12.0](#v1120-calendar-text). Parse strictly first, and fall back when the error is
`ErrNonConformingRule`, so you can find and fix the stored rules that need it:

```go
r, err := rrule.StrToRRule(stored)
if errors.Is(err, rrule.ErrNonConformingRule) {
	r, err = rrule.Parser{Lenient: true}.RRule(stored) // as v1.10.0, apart from the v1.12.0 exceptions
	needsMigration = err == nil
}
if err != nil {
	// The text has a fault v1.10.0 also rejected, or another fault besides.
}
```

The same pattern works for rule sets with `Parser{Lenient: true}.RRuleSet` and
`RRuleSetFromLines`. The error message says what to change, for example
`BYMONTHDAY=5 cannot be used with FREQ=WEEKLY; choose another frequency, or use
BYDAY to pick weekdays (RFC 5545 section 3.3.10)`.

Handle an error from the lenient parse too. `ErrNonConformingRule` names only
the first fault found; the same text can have another fault that v1.10.0 also
rejected, such as a later invalid RDATE line in a set. In that case the lenient
parse fails as well.

### Callers of the options functions: fall back on any error

`StrToROption` and `StrToROptionInLocation` now also check value ranges, which
v1.10.0 left to `NewRRule`. A stored text such as `FREQ=YEARLY;BYMONTH=13`, which
v1.10.0 parsed into options, now fails with `bymonth must be between 1 and 12`.
That error keeps `NewRRule`'s text and does **not** wrap `ErrNonConformingRule`.
If you must load every stored options text, fall back on any error:

```go
opt, err := rrule.StrToROption(stored)
if err != nil {
	opt, err = rrule.Parser{Lenient: true}.ROption(stored, time.UTC)
}
```

Such a rule could never be built into an `RRule`: `NewRRule` rejects it in both
versions.

### Rewriting stored rules

After a rule has been loaded, correct the stored text to a conforming form; the
error message suggests what to write. Do not assume that `String()` on a leniently
parsed rule produces conforming text: it can repeat the forbidden combination,
for example `FREQ=WEEKLY;BYMONTHDAY=5`. For rules that default parsing accepts,
`String()` gives text that default parsing accepts again.

### Error text changes for rule sets

A failing RRULE line in a rule set now returns
`invalid RRULE line "<line>": <cause>` and wraps the cause, in both modes. The
previous `StrToROption failed:` and `NewRRule failed:` prefixes are gone. Code
that matched those strings should use `errors.Is` or `errors.Unwrap` instead.

<a id="migrating-to-the-new-module-path"></a>

## v1.9.0: the module path changes

Version v1.9.0 changes the module from `github.com/teambition/rrule-go` to
`github.com/kentonium3/rrule-go`. The package name remains `rrule`. The steps below
apply to the [published v1.9.0 release](https://github.com/kentonium3/rrule-go/releases/tag/v1.9.0).
Existing immutable releases remain available to consumers pinned to them.

## Check dependencies before changing replacements

Before removing an old-path replacement, inspect both module requirements and
package imports in your application and its dependencies:

```sh
go mod graph
go mod why -m github.com/teambition/rrule-go
go list -deps -test -f '{{.ImportPath}}: {{join .Imports " "}}' ./...
```

Look for `github.com/teambition/rrule-go` in the selected packages and their
imports. A module requirement alone does not prove which packages still use it;
a single `go mod why` chain is not a complete inventory. Repeat package inspection
for the build tags and platforms you actually support, including relevant tests.

If dependencies still import the old path, removing the replacement can select
original upstream code again and lose this fork's panic/hang fixes. This risk
exists even when no rrule types cross an API boundary. Coordinate those
dependencies' migration first, or keep the existing pinned v1.8.3 replacement
arrangement until ready. Passing application tests alone does not prove those
fixes remain active. Do not delete legitimate old transitive dependencies merely
to make the graph look clean.

Types declared under different import paths are distinct Go named types. If your
APIs exchange values such as `rrule.ROption` or `*rrule.RRule` with a dependency,
migrate both sides together. This module-path change adds no compatibility bridge.

## Change imports and select your dependency case

After the preflight, change application imports:

```go
// Before:
import "github.com/teambition/rrule-go"
// After:
import "github.com/kentonium3/rrule-go"
```

Keep calls such as `rrule.NewRRule` and `rrule.DAILY` unchanged. Select one case
below; the two replacement-removal commands are alternatives.

### Direct upstream dependency without a replacement

Change the imports and omit the replacement-removal step. Continue with
[install and test](#install-and-test).

### Replacement applying to all old-module versions

For a directive such as:

```go
replace github.com/teambition/rrule-go => github.com/kentonium3/rrule-go v1.8.3
```

Remove it only after the dependency preflight permits migration:

```sh
go mod edit -dropreplace=github.com/teambition/rrule-go
```

Then continue with install and test.

### Replacement with a version-specific left side

For a directive such as:

```go
replace github.com/teambition/rrule-go v1.8.2 => github.com/kentonium3/rrule-go v1.8.3
```

Use the actual version on the **left** side, not the replacement's v1.8.3:

```sh
go mod edit -dropreplace=github.com/teambition/rrule-go@v1.8.2
```

Then continue with install and test.

## Install and test

Install v1.9.0 and verify your application:

```sh
go get github.com/kentonium3/rrule-go@v1.9.0
go mod tidy
go test ./...
```

Review `go.mod` and `go.sum`, check selected sources and imports again, and run
your normal application checks for supported configurations. Tidy removes unused
direct requirements; retain any old requirement that is legitimately still used,
subject to the protective-fix preflight above.

## Separate ROption literal migration

Version v1.9.0 also includes an independent compatibility change:
unexported parse metadata makes external positional `ROption` literals invalid.
Convert them to keyed literals, for example:

```go
rrule.ROption{Freq: rrule.DAILY, Count: 3}
```

Exported signatures and keyed callers remain supported. See
[v1.9.0 changes](CHANGELOG.md) for the accompanying recurrence
corrections and input-validation changes.

## Check DTSTART parsing and serialization

Inventory whether calls to `StrToROption` or `StrToRRule` parse a complete
`DTSTART` plus `RRULE`, or a bare rule fragment. A parsed `DTSTART` enables
date/time-form validation: an invalid `DTSTART`/`UNTIL` pair can fail before
your code replaces `opt.Dtstart`. Ordinary programmatic `NewRRule` options are
not retroactively subject to that textual-pair validation. See the
[DTSTART/UNTIL pairing upgrade note](CHANGELOG.md#upgrade-notes).

Valid parsed floating and DATE values now retain their forms when serialized;
bare fragments keep their documented UTC-UNTIL convention. Review stored-text
and round-trip expectations against the
[floating and DATE serialization change](CHANGELOG.md#changed).
Keep `DTSTART` when it defines the recurrence: stripping it can lose the anchor,
implicit selectors and nominal cadence across a daylight-saving gap. Any adapter
for an application's separate anchor or legacy text contract needs its own
compatibility checks; removing `DTSTART` is not a general migration step.

## Temporary local candidate checks

A maintainer may verify an unpublished checkout in a disposable consumer module
using a local replacement. After changing imports and applying the appropriate
old-replacement removal above, set `candidate_dir` to that checkout's absolute
path and use:

```sh
GOWORK=off GOPROXY=off go mod edit -require=github.com/kentonium3/rrule-go@v1.9.0
GOWORK=off GOPROXY=off go mod edit -replace=github.com/kentonium3/rrule-go="$candidate_dir"
GOWORK=off GOPROXY=off go mod tidy
GOWORK=off GOPROXY=off go list -m -json all
GOWORK=off GOPROXY=off go test ./...
```

This replacement is temporary verification scaffolding, not a production
installation recommendation. It proves only local candidate behavior; it does
not verify a public tag, download, checksum, or package-documentation indexing.
Discard the disposable fixture after checking it. Verify the real public
installation separately after release using the commands above.
