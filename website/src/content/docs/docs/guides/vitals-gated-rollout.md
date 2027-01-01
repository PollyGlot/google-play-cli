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

If the halt itself fails (Play answers 5xx, the network drops), the run exits
with the code of that failure, `40` for a 5xx, not `70`. The verdict still
comes out: see [When the halt fails](#when-the-halt-fails).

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

Run the gate **once a day**: vitals refresh daily. On its own the gate cannot
tell whether the day it judged was measured before or after its previous step,
so a retry of the job could take a second step on the same data. The job below
therefore keeps the date of the last step in the Actions cache and passes it as
`--last-step-date`: the gate then advances only on vitals of a later day, and
holds with exit `71` otherwise. Play publishes a day of vitals with a delay, so
expect each step to take a few days, not one.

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
      - uses: PollyGlot/setup-gplay@v1

      - uses: actions/cache/restore@v4
        with:
          path: last-step
          key: play-gate-last-step-${{ github.run_id }}-${{ github.run_attempt }}
          restore-keys: play-gate-last-step-

      - name: Advance, hold or halt the production rollout
        id: gate
        run: |
          last_step=1970-01-01
          if [ -f last-step ]; then read -r last_step < last-step; fi
          status=0
          gplay releases gate --package com.example.myapp --track production \
            --steps 1,5,20,50,100 --last-step-date "$last_step" \
            --confirm --output json > gate.json || status=$?
          if jq -e '.result.status == "inProgress" or .result.status == "completed" or .error.code == "COMMIT_OUTCOME_UNKNOWN"' gate.json > /dev/null; then
            TZ=America/Los_Angeles date +%F > last-step
            echo "stepped=true" >> "$GITHUB_OUTPUT"
          fi
          jq -r '.decision // empty | "\(.action): \(.reason)"' gate.json
          jq -r '.health.release // empty | "release \(.name) versionCodes \(.versionCodes | join(","))"' gate.json
          halt=$(jq -r '.haltState // empty' gate.json)
          if [ "$halt" = not_applied ] || [ "$halt" = unknown ]; then
            why=$(jq -r '.error.message | gsub("[\r\n]+"; " ")' gate.json)
            if [ "$halt" = unknown ]; then
              echo "::error title=Degraded release may not be halted::check the live track now. $why"
            else
              echo "::error title=Degraded release not halted::halt it if it is still served. $why"
            fi
            exit "$status"
          fi
          case "$status" in
            0)  echo "healthy: advanced, completed, or at the top of the ladder" ;;
            71) echo "::notice::not enough data yet: held, nothing written" ;;
            70) echo "::error::crash or ANR rate over its threshold: rollout halted"; exit 1 ;;
            *)  exit "$status" ;;
          esac

      - uses: actions/cache/save@v4
        if: always() && steps.gate.outputs.stepped == 'true'
        with:
          path: last-step
          key: play-gate-last-step-${{ github.run_id }}-${{ github.run_attempt }}

      - name: Keep the gate report
        if: always()
        uses: actions/upload-artifact@v4
        with:
          name: gate-report
          path: gate.json
```

The date is the day of the step in America/Los_Angeles, the time zone of the
vitals. It is also written when the answer to the commit was lost, since the
step may be live. GitHub drops a cache nobody reads for seven days, and a cache
written on another branch is not visible from the default one: in both cases the
next run has no date and starts from `1970-01-01`, which holds nothing back. Any other store works,
as long as the date survives from one run to the next.

`--confirm` is required on production for every live run: a healthy verdict
puts the release in front of more users. The job fails on `70` so a halt
reaches a human; once fixed, resume the release with
`gplay releases resume --package com.example.myapp --track production --version-code <versionCode> --confirm`,
taking the versionCode from the job log or the `gate-report` artifact
(`.health.release.versionCodes` in `gate.json`), or from
`gplay releases list --track production`.
Without `--version-code`, `resume` picks the only halted release and stops with
exit 60 when there are two. The next run picks the release up from its fraction.

### When the halt fails

A degraded release that could not be halted is the one outcome that cannot wait
for tomorrow's run, so the job checks for it before it reads the exit code.
`haltState` in `gate.json` says what happened to the halt:

| `haltState` | Meaning | What to do |
|---|---|---|
| `applied` | the release is halted (exit `70`) | fix it, then resume |
| `not_applied` | the halt was not written: the release is still served, unless `.error.message` says it changed since the verdict | re-run the job, or halt by hand with `gplay releases halt --package com.example.myapp --track production --version-code <versionCode>` |
| `unknown` | the commit was sent and its answer was lost: the release may be halted or still served | check `gplay releases list --package com.example.myapp --track production` first |

`error` holds the failure (`code`, `exitCode`, `retryable`, `message`), and the
exit code is the failure's own. The job log then shows, for a 503 from Play:

```text
Degraded release not halted: halt it if it is still served. releases gate: halt not applied, the release is still served at userFraction 20%: vitals health: release 1.4.0 (versionCodes 140) on track production is degraded: userPerceivedCrashRate 3% over the 1.09% threshold (versionCode 140); the halt failed: tracks.update on com.example.myapp: backend error (HTTP 503)
```

Any other exit fails the job, `30` included. `30` means the gate found no
release in progress: the gate already halted or completed it, nothing has
started yet, or `--package` or `--track` names the wrong app or track (Play
answers 404, also exit `30`). The job cannot tell these apart, so it stays red
until a human looks; disable the schedule between rollouts rather than
reading `30` as success.

`gate.json` carries the whole decision: `decision` (`action`,
`fromUserFraction`, `toUserFraction`, `reason`), `health` (the full
`vitals health` report: each rate, its distinct users, its threshold and the
day it was read on) and `result`, the release as written. A run that decided to
halt adds `haltState`, and `error` when the halt failed.

## Tuning

- `--crash-threshold` and `--anr-threshold` take a fraction (`0.005`) or a
  percentage (`0.5%`) stricter or looser than Play's.
- `--min-users` (default 1000) is how many distinct users a rate must rest on
  before the gate trusts it; below it, the run holds.
- `--max-age-days` (default 5) is how old the day of vitals may be. If Play
  stops refreshing them, a healthy reading older than that no longer advances
  the rollout: the run holds with exit `71` and names the day. A degraded
  reading still halts.
- `--steps` accepts fractional percentages (`0.5,2,10,50,100`).

## When the gate refuses

| Exit | Why | What to do |
|---|---|---|
| `2` | `--steps` missing, not increasing, or out of `(0, 100]`; `--last-step-date` empty or not `YYYY-MM-DD` | fix the ladder or the date |
| `3` | production without `--confirm` | add `--confirm` |
| `4` | `GPLAY_READONLY` is set | run with `--dry-run`, or unset it |
| `60` | two releases in progress, an explicit Edit pinned with `gplay edits begin` (refused under `--dry-run` too), or the release changed between the verdict and the write | inspect with `gplay releases list --track production`, commit or discard the pinned Edit, or re-run |

## Related

- [Release flow](/docs/guides/release-flow/): the manual rollout this automates
- [Exit codes](/docs/concepts/exit-codes/)
- [CI/CD integration](/docs/guides/ci-cd/): installing gplay and passing the credential
