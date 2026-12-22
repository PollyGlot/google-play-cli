---
title: Tracks & releases
description: Standard and closed tracks, safe production defaults, the staged rollout state machine, and how gplay targets releases.
sidebar:
  order: 6
---

## Tracks

Google Play provisions four **standard tracks** for every app, in promotion
order: `internal`, `alpha`, `beta`, `production`. Beyond those, an app can
have **closed tracks** with custom names (`qa-team`, `external-beta`, …),
the only kind gplay can create, because closed testing is the only type the
API's create endpoint supports:

```sh
gplay tracks create qa-team
```

There is no `tracks delete`: the API exposes none, and removing a track is a
Play Console-only gesture.

The `--track` flag on release commands is **passthrough**: any string is
accepted, so closed tracks work everywhere the four standard names do. A
typo'd track name fails at the API, and gplay never auto-creates a track as a
side effect.

## Safe production defaults

What status a new release gets depends on the target track:

| Target track | Default status | Default userFraction |
| --- | --- | --- |
| `production` | **`draft`** | n/a |
| `internal` / `alpha` / `beta` / closed | `completed` | n/a |

Shipping to real users is always explicit: `--complete` (100%) or
`--staged <fraction>`, and on production those additionally require
`--confirm`. A fraction exists only on a staged release and is strictly
between 0 and 1: a completed release carries none, and `--staged 1.0` is
refused in favor of `--complete`. Everything else defaults to the behavior you'd expect from a
testing track.

## The rollout state machine

Each transition on a staged production rollout is its own verb:

```sh
gplay releases rollout --track production --staged 0.05 --confirm   # set userFraction
gplay releases halt --track production                      # pause on bad metrics
gplay releases resume --track production --confirm          # continue
gplay releases complete --track production --confirm        # → 100%, completed
```

A track holds one completed release at most. During a staged rollout that
is the previous full rollout, so `complete` replaces it in the same update,
as the Play Console does, and names its versionCode as superseded. Halted
and draft releases on the track are left untouched.

## Targeting a release

- `releases upload <aab>` reads the versionCode **from the AAB**, never a
  flag, so it can't disagree with the artifact.
- `promote` / `rollout` / `halt` / `resume` / `complete` target the
  **latest** release on the track. Override with `--version-code N` or
  `--release-name <name>`. If two releases coexist on the track (e.g. one
  `inProgress` and one `halted`) and no selector is passed, gplay **refuses
  with exit `60`** rather than guess.

## Release notes

Two mutually exclusive flags on `releases upload`:

- `--release-notes "<text>"`: one text, applied to the app's default
  language.
- `--release-notes-dir <dir>`: one file per locale (`en-US.txt`,
  `fr-FR.txt`, …), with an optional `default.txt` fallback for locales
  without a dedicated file.

Notes must be valid UTF-8: any other encoding fails with exit `20`, naming the
file. On `releases upload`, a directory that holds no `<locale>.txt` or
`default.txt` prints a warning and the release goes out without release notes.

## Country availability

Per-track country availability (`syncWithProduction`, `restOfWorld`,
targeted countries) is **read-only on the API**, so gplay surfaces it as a
read: `gplay tracks availability view --track production`. Changing it is a
Play Console gesture.

## Related

- [Release flow guide](/docs/guides/release-flow/)
- [Testers guide](/docs/guides/testers/)
- [`gplay releases` reference](/docs/reference/releases/)
