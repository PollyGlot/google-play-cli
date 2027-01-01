---
title: Release flow
description: "The complete gplay release lifecycle: upload an AAB to internal, promote through beta, stage a production rollout, ramp, halt, or complete it."
sidebar:
  order: 1
---

This is the canonical path an Android release takes through gplay, from CI
build to 100% of production users. All commands assume a
[pinned package](/docs/concepts/configuration/); add
`--package com.example.myapp` otherwise.

## 1. Upload to internal

```sh
gplay releases upload app/build/outputs/bundle/release/app-release.aab \
  --track internal \
  --release-notes-dir ./whatsnew
```

The versionCode is read from the AAB itself. On a testing track the release
lands as `completed` at 100% of that track's audience. Behind the scenes
this is one [implicit Edit](/docs/concepts/edits/):
`edits.insert → tracks.get → bundles.upload → tracks.update → edits.commit`, auto-discarded
if anything fails.

## 2. Promote a green build

```sh
gplay releases promote --from internal --to beta
```

Promotion copies the **release** on the source track to the target:
same versionCode, no re-upload. Add `--version-code N` (or
`--release-name <name>`) when the source track holds more than one release;
if it's ambiguous and you pass nothing, gplay refuses with exit `60` rather
than guess.

## 3. Enter production, as a draft

```sh
gplay releases promote --from beta --to production
```

By default this creates a **draft** release on production: visible in the
Play Console, shipped to nobody. This is
[deliberate](/docs/concepts/tracks-and-releases/): reaching real users is
always an explicit step.

The release already serving production stays in service: a draft reaches
nobody, and a staged rollout (`--staged`) reaches only its share of users. Only
a full rollout supersedes it. A draft, halted or in-progress release on the
destination is superseded in every case. `--plan` names both groups before you
send anything:

```sh
gplay releases promote --from beta --to production --staged 0.05 --plan
```

`releases upload --plan` answers the same question for a new build: it checks
the artifact, reads the track and uploads nothing.

## 4. Stage, ramp, complete

```sh
# Start at 5% of users (requires --confirm on production).
gplay releases rollout --track production --staged 0.05 --confirm

# Ramp up over the following days.
gplay releases rollout --track production --staged 0.20 --confirm
gplay releases rollout --track production --staged 0.50 --confirm

# Finish: status → completed, userFraction removed (a full rollout).
gplay releases complete --track production --confirm
```

## If metrics go bad

```sh
gplay releases halt --track production                # pause the staged rollout
gplay releases resume --track production --confirm    # continue after the fix
```

During a rollout the track also holds the completed release that still serves
everyone else. `halt` picks the release in progress and `resume` the halted
one, and both name it on stderr; pass `--version-code` when two releases share
that status.

A halted release stays on the track; `resume` picks it up where it stopped.
Halting never needs `--confirm`, because reducing exposure is always safe.
Resuming reaches real users again, so it does.

To let the crash and ANR rates decide each step instead, run
`gplay releases gate` from a daily CI job: see
[Vitals-gated rollout](/docs/guides/vitals-gated-rollout/).

## Inspecting state

```sh
gplay releases list --track production
gplay tracks view --track production
```

Both support `--output json` (the raw API shape) for scripting; see
[output formats](/docs/concepts/output-formats/).

## Check review and publication status

`gplay releases lifecycle list` (experimental) reads lifecycle summaries without opening
an Edit:

```sh
gplay releases lifecycle list --package com.example.app --track production
gplay releases lifecycle list --track production --output json
```

Use `releaseLifecycleState` to distinguish `IN_REVIEW`,
`APPROVED_NOT_PUBLISHED`, `NOT_APPROVED` and `PUBLISHED` (each has the
`RELEASE_LIFECYCLE_STATE_` prefix). A `completed` rollout in `releases list`
does not prove the release has passed review or is available to users.
`PUBLISHED` also covers partial rollouts and halted releases that can be resumed.

The API returns at most 20 non-obsolete releases for the requested track. It
does not return rejection reasons or the review state of unrelated Listing and
policy changes. JSON output preserves the upstream response verbatim.

## Rehearsing a write

Every write verb accepts `--dry-run`: inputs are validated and the exact
payload is printed, with **no HTTP call**. Use it in CI to lint a release
step before the real run. One exception: `releases gate --dry-run` reads the
track and the vitals, since it has nothing to decide on otherwise, and still
writes nothing.

`releases upload --dry-run` reads the versionCode from the artifact's manifest,
and prints `0` only when it cannot be read.

## Related

- [CI/CD guide](/docs/guides/ci-cd/): this flow in GitHub Actions
- [`gplay releases` reference](/docs/reference/releases/)
