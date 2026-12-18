<!--
THIS IS A GENERATED FILE. Any changes you make to it directly will be blown away.
Instead, edit a corresponding `.change.md` file and run `hark build`.
-->

# Changelog

## <a id="1-5-0"></a>1.5.0 - 2026-12-18
* [#23](https://github.com/stripe/hark/pull/23) attempt to add `pr_url` to changefiles during `hark release` <!-- .hark/changes/2026-12-16_xavdid_backfill-pr-urls.change.md -->
* [#26](https://github.com/stripe/hark/pull/26) Add new validations to `hark validate` for SDKs <!-- .hark/changes/2026-12-16_xavdid_new-validations.change.md -->
  - when working on an SDK changelog, adds stripe-docs specific validations to make sure importing goes smoothly
  - this includes:
    - no smart quotes
    - no generic link text (e.g. "click here")
    - no images
    - no links in titles
* [#24](https://github.com/stripe/hark/pull/24) validate that slugs are unique within a pinned API version <!-- .hark/changes/2026-12-16_xavdid_unique-slugs.change.md -->

### CLI
* [#26](https://github.com/stripe/hark/pull/26) Add `--fix` to `hark validate` <!-- .hark/changes/2026-12-17_xavdid_fix-flag.change.md -->

## <a id="1-4-0"></a>1.4.0 - 2026-12-16

### CLI
* [#13](https://github.com/stripe/hark/pull/13) add the `hark changes` command to list changefiles in a release (`--release VERSION`) or the unreleased queue (`--unreleased`). <!-- .hark/changes/2026-12-16_jar-stripe_changes-command.change.md -->
* [#13](https://github.com/stripe/hark/pull/13) `hark new` and `hark release` take a `--date YYYY-MM-DD` flag to use a specific date instead of today's. <!-- .hark/changes/2026-12-16_jar-stripe_date-flag.change.md -->
* [#13](https://github.com/stripe/hark/pull/13) `hark inspect` reads a JSON array of paths from stdin when no paths are given as arguments, so you can pipe `hark changes` directly into it. <!-- .hark/changes/2026-12-16_jar-stripe_inspect-stdin.change.md -->

## <a id="1-3-0"></a>1.3.0 - 2026-12-16
* [#20](https://github.com/stripe/hark/pull/20) Include a comment pointing to the original changefile when rendering <!-- .hark/changes/2026-12-09_xavdid_source-comments.change.md -->

## <a id="1-2-1"></a>1.2.1 - 2026-12-09
* [#16](https://github.com/stripe/hark/pull/16) add validation that forbids `metadata.channel` inside the `releases.json` file unless `metadata.language` is an SDK <!-- .hark/changes/2026-12-07_xavdid_forbid-non-sdk-channel.change.md -->
  - there's a temporary exception for existing files which set `metadata.channel` to `"ga"`, but that will be removed as soon as known non-sdk callers have dropped the field

### CLI
* [#9](https://github.com/stripe/hark/pull/9) `hark validate` and `hark release` fail if anything under `.hark/` or `CHANGELOG.md` is a symbolic link <!-- .hark/changes/2026-12-03_xavdid_reject-symlinks.change.md -->

### Github Actions
* [#4](https://github.com/stripe/hark/pull/4) the `require-migration-guide` action ignores `semver_level: major` changefiles that already have a `released_in_version`, so backfilling release history doesn't demand a migration guide <!-- .hark/changes/2026-10-01_jar-stripe_migration-guide-ignores-released.change.md -->
* [#5](https://github.com/stripe/hark/pull/5) the `require-migration-guide` action can be skipped by checking a `skip-migration-guide` box in the PR description, like `skip-changefile` <!-- .hark/changes/2026-10-02_jar-stripe_skip-migration-guide.change.md -->
* [#6](https://github.com/stripe/hark/pull/6) the `checks`, `require-changefile`, `require-migration-guide`, and `validate-changefiles` actions take a `working-directory` input, for repos whose `.hark` directory isn't at the root <!-- .hark/changes/2026-11-18_mark-kogan-stripe_working-directory-input.change.md -->
* [#19](https://github.com/stripe/hark/pull/19) The `checks` and `require-changefile` actions accept a `skip-changefile` input (default `'false'`). Exactly `'true'` or a checked description checkbox skips only the new-changefile requirement; `require-changefile` reports either opt-out in its `skipped` output. <!-- .hark/changes/2026-12-08_jar-stripe_skip-changefile-input.change.md -->

## <a id="1-2-0"></a>1.2.0 - 2026-09-18
* [#3](https://github.com/stripe/hark/pull/3) add support for non-SDK repositories <!-- .hark/changes/2026-09-18_jar-stripe_non-sdk-repositories.change.md -->
  - `hark release` only seeds the next migration guide in SDK repositories (those with `metadata.language`)
  - `metadata.language` is now optional

## <a id="1-1-0"></a>1.1.0 - 2026-09-17
* [#2](https://github.com/stripe/hark/pull/2) add `hark inspect` command to read changefile frontmatter and output JSON for each supplied file. this output currently contains the `path` and `semver_level`. <!-- .hark/changes/2026-09-16_jar-stripe_inspect-command.change.md -->

## <a id="1-0-1"></a>1.0.1 - 2026-09-15
* separate a change's body from its title with a blank line unless the body opens with a list, so prose and code blocks render correctly <!-- .hark/changes/2026-09-15_xavdid_body-spacing.change.md -->
* `hark new` seeds empty changefiles with a comment explaining best practices <!-- .hark/changes/2026-09-15_xavdid_seed-changefiles.change.md -->
* `hark release` creates `.hark/migration-guides/v<MAJOR + 1>.md` when cutting a GA release (if it's not there already), ensuring there's always a place to write the migration guide <!-- .hark/changes/2026-09-15_xavdid_seed-migration-guides.change.md -->
* strip HTML comments out of changefile bodies and release intros when rendering a CHANGELOG <!-- .hark/changes/2026-09-15_xavdid_strip-html-comments.change.md -->
* validate that slugs are alphanumeric and/or hyphens <!-- .hark/changes/2026-09-15_xavdid_validate-slugs.change.md -->

## <a id="1-0-0"></a>1.0.0 - 2026-09-14
* [#1](https://github.com/stripe/hark/pull/1) initial public release! <!-- .hark/changes/2026-09-14_xavdid_initial-release.change.md -->
