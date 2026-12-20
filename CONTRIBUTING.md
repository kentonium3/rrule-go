# Contributing

Thanks for helping. This is a maintained fork of teambition/rrule-go.

## Reporting a problem

Open an issue using one of the forms. For a bug, give the exact rule and DTSTART, what you expected
and what you got. Behaviour follows [RFC 5545](https://www.rfc-editor.org/rfc/rfc5545), so if you can,
cite the section your expectation rests on. What python-dateutil returns for the same rule is useful
too, but where it differs from the RFC, the RFC wins.

Security problems (panics, hangs, runaway resource use) go through private reporting instead. See
[SECURITY.md](SECURITY.md).

## Changing the code

- Keep the module path (`github.com/kentonium3/rrule-go`), exported signatures and keyed
  callers compatible, and preserve the Go 1.16 minimum. The v1.9.0 migration changes
  the old module path and requires keyed external `ROption` literals; see
  [MIGRATION.md](MIGRATION.md). Further changes that would break existing callers
  need an issue first.
- Add a test that fails before your change and passes after it.
- Before opening a pull request, run:

  ```bash
  go vet ./...
  go test -race ./...
  ```

- Use [Conventional Commits](https://www.conventionalcommits.org/) for commit messages, for example
  `fix: stop BYSETPOS from skipping the last period`.
- Open pull requests against the `main` branch.

## Changelog

You don't need to edit [CHANGELOG.md](CHANGELOG.md). Describe the user-visible effect in the pull
request instead: the old and new behavior and, for a breaking change, what callers must do. The
maintainer writes or edits the final changelog entry.

If you'd like to propose an entry, add it under `## [Unreleased]` and run
`go run ./tools/changelog check`, which CI also runs. Routine internal changes need no entry.

## After you open a pull request

- CI must pass before a pull request is reviewed for merge.
- The maintainer reviews every pull request and may request an automated review as well.
- The maintainer merges pull requests and decides when a change is released and with what version.
  Release steps are in [docs/releasing.md](docs/releasing.md) for reference; contributors don't
  need them.

By contributing you agree that your work is released under the MIT license in [LICENSE](LICENSE).
