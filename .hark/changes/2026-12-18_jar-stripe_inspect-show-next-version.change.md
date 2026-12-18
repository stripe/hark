---
title: Add `--show-next-version` to `hark inspect`, which prints the semver level of the next version based on the supplied changefiles
pr_url: https://github.com/stripe/hark/pull/14
semver_level: minor
section: CLI
---

It prints `major`, `minor` or `patch` (the highest level among the changefiles) instead of the JSON array, or nothing if no changefiles are supplied.
