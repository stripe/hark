---
title: Add the `prepare-release-pr` action, which opens a release PR for the Hark roots in a repository
pr_url: https://github.com/stripe/hark/pull/14
semver_level: minor
section: Github Actions
---

It finds each root with pending changes, runs your prepare command once, and runs `hark release` for each root it selects. It uses `hark inspect --show-next-version` to find the highest pending bump in each root.
