# Changelog

## Unreleased

- [#26](https://github.com/stripe/hark/pull/26) validate that changefiles don't contain smart punctuation or generic link text
- [#24](https://github.com/stripe/hark/pull/24) validate that slugs are unique within a pinned API version
- [#23](https://github.com/stripe/hark/pull/23) attempt to add `pr_url` to changefiles during `hark release`

## 1.2.1

_released `2026-12-09`_

- [#15](https://github.com/stripe/hark/pull/15) add validation that forbids `metadata.channel` inside the `releases.json` file unless `metadata.language` is an SDK
  - there's a temporary exception for existing files which set `metatdata.channel` to `"ga"`, but that will be removed as soon as known non-sdk callers have dropped the field
- [#20](https://github.com/stripe/hark/pull/20) Include a comment pointing to the original changefile when rendering

### CLI

- add the `hark changes` command to list changefiles in a release (`--release VERSION`) or the unreleased queue (`--unreleased`).
- `hark inspect` reads a JSON array of paths from stdin when no paths are given as arguments, so you can pipe `hark changes` directly into it.
- [#9](https://github.com/stripe/hark/pull/9) `hark validate` and `hark release` fail if anything under `.hark/` or `CHANGELOG.md` is a symbolic link

### Github Actions

- The `checks` and `require-changefile` actions accept a `skip-changefile` input (default `'false'`). Exactly `'true'` or a checked description checkbox skips only the new-changefile requirement; `require-changefile` reports either opt-out in its `skipped` output.

- [#4](https://github.com/stripe/hark/pull/4) the `require-migration-guide` action ignores `semver_level: major` changefiles that already have a `released_in_version`, so backfilling release history doesn't demand a migration guide
- [#5](https://github.com/stripe/hark/pull/5) the `require-migration-guide` action can be skipped by checking a `skip-migration-guide` box in the PR description, like `skip-changefile`
- [#6](https://github.com/stripe/hark/pull/6) the `checks`, `require-changefile`, `require-migration-guide`, and `validate-changefiles` actions take a `working-directory` input, for repos whose `.hark` directory isn't at the root

## 1.2.0

_released `2026-09-18`_

- [#3](https://github.com/stripe/hark/pull/3) add support for non-SDK repositories
  - `hark release` only seeds the next migration guide in SDK repositories (those with `metadata.language`)
  - `metadata.language` is now optional

## 1.1.0

_released `2026-09-17`_

- [#2](https://github.com/stripe/hark/pull/2) add `hark inspect` command to read changefile frontmatter and output JSON for each supplied file. this output currently contains the `path` and `semver_level`.

## 1.0.1

_released `2026-09-15`_

- validate that slugs are alphanumeric and/or hyphens
- separate a change's body from its title with a blank line unless the body opens with a list, so prose and code blocks render correctly
- strip HTML comments out of changefile bodies and release intros when rendering a CHANGELOG
- `hark new` seeds empty changefiles with a comment explaining best practices
- `hark release` creates `.hark/migration-guides/v<MAJOR + 1>.md` when cutting a GA release (if it's not there already), ensuring there's always a place to write the migration guide

## 1.0.0

_released `2026-09-14`_

- [#1](https://github.com/stripe/hark/pull/1) initial public release!
