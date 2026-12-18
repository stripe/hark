# Release PRs

Use this action to maintain a release PR for a repository that tracks changes with Hark. You supply a command that decides what to release and updates your package files. The action runs Hark to record the releases, then opens or updates the PR.

## Set up your workflow

Check out the base branch with `persist-credentials: false` so your prepare command can't reuse the checkout token from Git configuration. Install Hark with support for `inspect --show-next-version` and any tools your command needs. Then add a step like this:

```yaml
- uses: stripe/hark/actions/prepare-release-pr@c18b3f0b6dc354cf1eab4bc4e9e1f2aad9651d2f
  with:
    prepare-command: ./scripts/prepare-release.sh
    token: ${{ secrets.RELEASE_PR_TOKEN }}
```

Use a shared concurrency group for workflow runs that update or approve the release PR.

In the default update mode, configure these inputs as needed:

- `token`: Required. It must be able to push to the release branch and open or update PRs.
- `base-branch`: Set this if your base branch isn't `master`.
- `head-branch`: Reserve this branch for the action. The default is `release/version-packages`.
- `expected-creator`: Reject an existing release PR opened by a different account.
- `pr-body`: Set the initial PR description.

See [`action.yml`](action.yml) for all inputs.

## Write your prepare command

The action runs your shell command in a clean checkout of the base commit, without passing it the PR creator token. It appends two arguments to the command. For the script above, those arguments are:

1. `$1`: Path to a temporary JSON file listing every tracked Hark root and its highest pending bump. Each `root` is relative to the checkout, and a root with no pending changes has a `null` bump.
2. `$2`: The [release date](#reproducible-release-dates) in `YYYY-MM-DD` format. Use this argument when generated filenames or file contents depend on the date. For example, pass it to [`hark new --date`](../../README.md#reproducible-dates) when creating a dependency changefile. A command that only updates package versions can ignore it.

Example input file:

```json
[{"root":".","bump":"minor"},{"root":"packages/example","bump":null}]
```

Choose the roots and versions to release, update package files, and add dependency changefiles if needed. Each selected root must have at least one pending changefile when your command finishes. To release a root with a `null` bump because a dependency changed, add a changefile for that dependency update. Write files to the working tree without staging or committing them.

Print only a JSON array to stdout, with one object per selected root. Use the `root` from the input file, the exact `version` you prepared (`MAJOR.MINOR.PATCH`, without a suffix), and the list of `packages` to show in the PR description. Send logs to stderr. If there is nothing to release, print `[]` and leave the checkout unchanged. A nonzero exit fails the action.

Example stdout:

```json
[{"root":".","version":"1.2.0","packages":["example"]}]
```

## What the action does

The action finds tracked Hark roots and runs `hark changes --unreleased | hark inspect --show-next-version` in each one. If at least one root has pending changes, it runs your prepare command once. It then runs `hark release` for each root your command selected, using the version it returned.

In update mode, the action stages the generated files, commits them to the release branch, and opens or updates the **Version packages** PR. Later updates replace only the generated package summary.

When there is nothing to release, the action closes the open release PR. After auto-merge is enabled, the action leaves the PR alone, even if there is nothing to release.

## Reproducible release dates

In update mode, the action passes the current UTC date to your prepare command and to `hark release`, then stores that date as the release commit's author date. In check mode, it reads the date from the release commit and passes it to both commands again. Using the supplied date for generated files lets the check reproduce the same Git tree on a later day.

## Verify a release PR

Before approving a release PR, fetch its head commit and check out its trusted base commit so the action runs the base version of your prepare command. Call the action with `mode: check` and set `head-sha` to the full SHA of the PR's head. Omit the `token` input in check mode.

The action verifies that the PR head is exactly one commit on the checked-out base and that regenerating the release produces the same Git tree. Before approval, your workflow must also verify that:

- The PR comes from the expected repository, branch, and author.
- The base commit is still current.
- The PR head still matches the SHA you checked.
