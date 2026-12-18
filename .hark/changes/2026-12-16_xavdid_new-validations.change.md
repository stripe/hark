---
title: Add new validations to `hark validate` for SDKs
pr_url: https://github.com/stripe/hark/pull/26
released_in_version: 1.5.0
---

- when working on an SDK changelog, adds stripe-docs specific validations to make sure importing goes smoothly
- this includes:
  - no smart quotes
  - no generic link text (e.g. "click here")
  - no images
  - no links in titles
