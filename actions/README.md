# `hark` actions

These are github actions that the SDKs depend on via their own `changelog.yml` files (plus some internal utilities).

All the externally relevant actions are combined into a `stripe/hark/actions/checks@master` composite for convenience. Pull requests can opt out of the changefile or migration-guide requirements with the `skip-changefile` and `skip-migration-guide` description checkboxes. Consuming workflows must include `edited` in `pull_request.types` for checkbox changes to rerun the checks.

## Configurable changefile opt-out

Both `checks` and `require-changefile` accept a `skip-changefile` string input, defaulting to `'false'`. Only the exact value `'true'` skips the requirement to add a new changefile. A checked `skip-changefile` description checkbox independently skips that requirement: supplying `'false'` does not override a checked checkbox. Values such as `'TRUE'`, `'1'`, and an empty string do not activate the input opt-out.

The `require-changefile` action's `skipped` output is `'true'` when either the input or checkbox requests a skip, and `'false'` otherwise. The checkbox helper always runs, including its restriction to `pull_request` events. The aggregate `checks` action still runs migration-guide enforcement and changefile content validation; neither is skipped by this input. The `working-directory` input is unchanged.

Callers choose their own policy. For example, a workflow can exempt Dependabot-authored PRs from adding a changefile (using the PR author rather than the actor so reruns retain the same policy):

```yaml
- uses: stripe/hark/actions/checks@master
  with:
    skip-changefile: ${{ github.event.pull_request.user.login == 'dependabot[bot]' }}
```

Hark does not automatically exempt Dependabot or any other author. Callers that omit the input retain the existing checkbox-only opt-out behavior.

## Building hark from source

`checks` and `validate-changefiles` accept a `hark-from-source` input (`setup-hark` calls it `from-source`), defaulting to `'false'`. When it's exactly `'true'`, `hark validate` runs a binary built from the same commit as the actions instead of the latest release. This is for hark's own pull requests, so they're checked by the rules they change. The caller has to run `actions/setup-go` first; SDKs should leave it off.
