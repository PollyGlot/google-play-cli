---
title: Vitals-gated rollout
description: "Let a scheduled CI job advance, hold or halt a staged production rollout from its crash and ANR rates, with gplay releases gate."
sidebar:
  order: 2
---

A staged rollout usually waits on someone to open the Play Console, read the
crash and ANR rates, and widen it by hand. `gplay releases gate` does that
reading and that step for you, from a scheduled CI job, with no state of its
own: every run reads the track and the vitals from Play again.

`releases gate` is experimental: its flags and exit mapping may still change.

## What one run does

It judges the release in progress on `--track` exactly as
[`gplay vitals health`](/docs/reference/vitals/) does: the user-perceived crash
rate and ANR rate of each of its versionCodes, on the freshest complete day
Play reports, against Play's bad-behavior thresholds (1.09% crash, 0.47% ANR)
or yours. Then it acts on the verdict along the ladder you declare with
`--steps`:

| Verdict | Action | Exit |
|---|---|---|
| healthy | advance `userFraction` to the next step above the live one; a step of 100 completes the rollout | `0` |
| degraded | halt the release (it keeps its `userFraction`) | `70` |
| insufficient data | hold: nothing is written | `71` |

The current step is the live `userFraction`, read from Play. A rollout you
widened by hand to 10% on a `1,5,20,50,100` ladder advances to 20% next; the
gate never lowers a rollout. A ladder that stops below 100 (`1,5,20,50`)
holds at its top and leaves completing to you (`gplay releases complete`).

A track with no release in progress exits `30`, which is also what the next
run sees after the gate halted or completed the release.

## Try it first

The gate does not start a rollout; start it at the first step yourself:

```sh
gplay releases rollout --track production --version-code 1042 --staged 0.01 --confirm
```

Then preview a decision. `--dry-run` reads the track and the vitals, prints the
verdict, the decision and the transition it would make, and writes nothing.
It needs no `--confirm` and runs under `GPLAY_READONLY=1`:

```sh
gplay releases gate --track production --steps 1,5,20,50,100 --dry-run
```

## The scheduled job

Run the gate **once a day**. Vitals refresh daily, and the gate cannot tell
whether the day it judged was measured before or after its previous step: run
it every hour and it climbs the whole ladder on one day of data.

```yaml
# .github/workflows/play-gate.yml
name: Vitals-gated rollout

on:
  schedule:
    - cron: '0 15 * * *' # once a day, after Play's daily vitals refresh
  workflow_dispatch:

concurrency:
  group: play-gate
  cancel-in-progress: false

jobs:
  gate:
    runs-on: ubuntu-latest
    env:
      GPLAY_SERVICE_ACCOUNT: ${{ secrets.GPLAY_SERVICE_ACCOUNT }}
    steps:
      - run: curl -fsSL https://gplay.sh/install | sh

      - name: Advance, hold or halt the production rollout
        run: |
          status=0
          gplay releases gate --package com.example.myapp --track production \
            --steps 1,5,20,50,100 --confirm --output json > gate.json || status=$?
          jq -r '.decision // empty | "\(.action): \(.reason)"' gate.json
          jq -r '.health.release // empty | "release \(.name) versionCodes \(.versionCodes | join(","))"' gate.json
          case "$status" in
            0)  echo "healthy: advanced, completed, or at the top of the ladder" ;;
            71) echo "::notice::not enough data yet: held, nothing written" ;;
            70) echo "::error::crash or ANR rate over its threshold: rollout halted"; exit 1 ;;
            *)  exit "$status" ;;
          esac

      - name: Keep the gate report
        if: always()
        uses: actions/upload-artifact@v4
        with:
          name: gate-report
          path: gate.json
```

`--confirm` is required on production for every live run: a healthy verdict
puts the release in front of more users. The job fails on `70` so a halt
reaches a human; once fixed, resume the release with
`gplay releases resume --package com.example.myapp --track production --version-code <versionCode> --confirm`,
taking the versionCode from the job log or the `gate-report` artifact
(`.health.release.versionCodes` in `gate.json`), or from
`gplay releases list --track production`: the
track usually still holds the previous completed release, and without it the
command stops on an ambiguous target (exit 60). The next run picks the release
up from its fraction.

Any other exit fails the job, `30` included. `30` means the gate found no
release in progress: the gate already halted or completed it, nothing has
started yet, or `--package` or `--track` names the wrong app or track (Play
answers 404, also exit `30`). The job cannot tell these apart, so it stays red
until a human looks; disable the schedule between rollouts rather than
reading `30` as success.

`gate.json` carries the whole decision: `decision` (`action`,
`fromUserFraction`, `toUserFraction`, `reason`), `health` (the full
`vitals health` report: each rate, its distinct users, its threshold and the
day it was read on) and `result`, the release as written.

## Tuning

- `--crash-threshold` and `--anr-threshold` take a fraction (`0.005`) or a
  percentage (`0.5%`) stricter or looser than Play's.
- `--min-users` (default 1000) is how many distinct users a rate must rest on
  before the gate trusts it; below it, the run holds.
- `--steps` accepts fractional percentages (`0.5,2,10,50,100`).

## When the gate refuses

| Exit | Why | What to do |
|---|---|---|
| `2` | `--steps` missing, not increasing, or out of `(0, 100]` | fix the ladder |
| `3` | production without `--confirm` | add `--confirm` |
| `4` | `GPLAY_READONLY` is set | run with `--dry-run`, or unset it |
| `60` | two releases in progress, an explicit Edit pinned with `gplay edits begin` (refused under `--dry-run` too), or the release changed between the verdict and the write | inspect with `gplay releases list --track production`, commit or discard the pinned Edit, or re-run |

## Related

- [Release flow](/docs/guides/release-flow/): the manual rollout this automates
- [Exit codes](/docs/concepts/exit-codes/)
- [CI/CD integration](/docs/guides/ci-cd/): installing gplay and passing the credential
