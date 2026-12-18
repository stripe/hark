---
title: add validation that forbids `metadata.channel` inside the `releases.json` file unless `metadata.language` is an SDK
pr_url: https://github.com/stripe/hark/pull/16
released_in_version: 1.2.1
---

- there's a temporary exception for existing files which set `metadata.channel` to `"ga"`, but that will be removed as soon as known non-sdk callers have dropped the field
