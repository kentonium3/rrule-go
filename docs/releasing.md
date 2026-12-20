# Releasing

These steps are for the maintainer. Contributors don't need them: see
[CONTRIBUTING.md](../CONTRIBUTING.md).

## Changelog entries

Every user-facing change merged to `main` has an entry in [CHANGELOG.md](../CHANGELOG.md) under
`## [Unreleased]`. Use only populated categories, in this order: Breaking, Upgrade Notes, Added,
Changed, Fixed, Deprecated, Removed, Security.

Start each entry with a short bold headline describing the effect. Explain the previous and new
behavior when that helps users; breaking changes must include migration instructions. Link public
issues or pull requests and credit retained contributions. Routine internal changes need no entry.
Keep future plans in the roadmap and private security details in private reporting until
disclosure is appropriate.

`go run ./tools/changelog check` validates headings, category order, duplicate versions, real
dates, populated release sections and conflict markers. CI runs the same check. Editorial accuracy
still needs review. An empty Unreleased section is allowed, but empty category headings are not.

## Preparing a release

Review the changes included in the release, move the relevant Unreleased entries into
`## [X.Y.Z] - YYYY-MM-DD`, and leave `## [Unreleased]` for subsequent work. Use the actual release
date and the exact version of the intended Git tag (for example, `v1.8.4` corresponds to
`[1.8.4]`). The `go 1.16` directive in `go.mod` is the language compatibility floor, not the
release version.

Before tagging, validate the exact intended version and extract its notes:

```bash
go run ./tools/changelog check -version v1.8.4
go run ./tools/changelog extract -version v1.8.4
```

Replace `v1.8.4` with the release being prepared; prereleases use Go/SemVer spelling such as
`v1.9.0-rc.1`. Both commands fail for missing or unfinalized releases. The extract command writes
only that section's body to stdout, ready for a GitHub release's notes. Notes should use inline
links; document-level comparison link definitions are omitted. Use `-file PATH` to read a
different changelog.

Released sections are historical records: correct factual errors when necessary, but do not
restyle them or add changes that were not in that release.

## Tagging and publishing

After the release pull request merges and CI on `main` is green:

1. Create an annotated tag on the merge commit, `git tag -a vX.Y.Z -m "Release vX.Y.Z"`, and push
   it.
2. Publish a GitHub release for the tag, using the extracted section as its notes.

The tag CI check verifies that matching notes exist. It does not create a release or replace the
pre-tag checks.
