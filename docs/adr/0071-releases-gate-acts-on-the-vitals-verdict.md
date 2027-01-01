# ADR-0071: `releases gate` acts on the vitals verdict along a declared ladder

## Status

accepted (2026-12-06), amended 2026-12-22 (a failed halt reports its verdict,
[#1041](https://github.com/PollyGlot/google-play-cli/issues/1041)) and
2027-01-01 (the age of the vitals is bounded,
[#1001](https://github.com/PollyGlot/google-play-cli/issues/1001), and the caller
can date the last step,
[#1094](https://github.com/PollyGlot/google-play-cli/issues/1094))

## Context

PRD [#980](https://github.com/PollyGlot/google-play-cli/issues/980) ties a staged
rollout to its vitals. Slice [#981](https://github.com/PollyGlot/google-play-cli/issues/981)
shipped the read-only half, `vitals health`
([ADR-0070](./0070-vitals-health-verdict-and-exit-71.md)). Slice
[#982](https://github.com/PollyGlot/google-play-cli/issues/982) acts on it: a
healthy release advances to the next step of a declared ladder, a degraded one
is halted, and insufficient data holds. The PRD forbids a daemon and local
state: every run recomputes from Play.

Seven questions had no precedent: the name, how the ladder is declared and
read, how often a run may move, the exit codes, the production gate, the
pinned Edit, and a change made between the verdict and the write.

## Decision

### Name and place: `releases gate`

- **Under `releases`**: it moves a rollout, and `releases` holds the commands
  that do (ADR-0070 drew the line from the `vitals` side).
- **`gate` is a domain verb** ([ADR-0019](./0019-canonical-verb-vocabulary.md)).
  It judges, then advances, holds or halts. `rollout` names one transition
  with a fraction the caller picks, `halt` another; `set` would claim a
  declared end state, while the gate's end state depends on data it reads.
  GLOSSARY.md already reserved the word for this action.
- **`[experimental]`** ([ADR-0042](./0042-one-zero-ga-and-stability-label-mechanism.md)):
  the ladder grammar and the exit mapping may move once it runs on a real
  rollout.

### The evaluation is `vitals health`'s

The command calls `healthcmd.Evaluate` and binds the same flags
(`--track`, `--crash-threshold`, `--anr-threshold`, `--min-users`,
`--max-age-days`) through
`healthcmd.BindFlags`, so the verdict cannot drift from `vitals health`. The
writes go through the orchestrator's `Rollout`, `Complete` and `Halt`, the
code behind `releases rollout`, `complete` and `halt`, targeting the judged
release by its first versionCode and its name.

### The ladder

- **`--steps` is required and has no default.** It lists increasing
  percentages (`1,5,20,50,100`; `0.5` and `5%` are accepted). A default
  ladder would let a bare `gplay releases gate --confirm` widen a production
  rollout; the named ladder is the opt-in, in the spirit of
  [ADR-0002](./0002-safe-production-defaults.md).
- **The current step is the live `userFraction`, never stored.** A healthy
  verdict moves to the smallest step strictly above it: a fraction set by hand
  between two steps (10% on `1,5,20`) advances to the step above (20%), and
  the gate never lowers a rollout. A step of exactly 100 completes the rollout
  (status `completed`, no fraction); a step just under 100 is an ordinary
  advance.
- **A ladder whose last step is below 100 caps the gate.** At or above that
  step a healthy release holds, exit `0`: completing stays a human's
  `releases complete`. A rollout set by hand above the last step holds too.

### One step per run

The gate cannot tell whether the day of data it judged was measured before or
after its previous step: Play reports no time for a fraction change, and the
PRD forbids local state. A run therefore moves at most one step, and the
schedule sets the pace. The guide schedules it daily, the rate vitals refresh
at; an hourly schedule would climb the whole ladder on one day of data.

**The caller can close that gap with `--last-step-date`** (added 2027-01-01).
Given the day of the last step, a healthy verdict counts only when every rate
was read on a later day, one that began after the step: at the top of a capped
ladder too, where there is nothing left to advance. A CI
retry or an hourly schedule then holds (exit `71`) instead of climbing the
ladder on one day of data. The date is in the time zone of the vitals, since it
is compared with their day; a malformed or empty one is exit `2`, so a job that
lost its date cannot silently run without the check. A degraded release is
halted whatever the date. gplay still stores nothing: the workflow keeps the
date, and the guide shows one way to do it. Without the flag nothing changes.

The day judged cannot be arbitrarily old: past `--max-age-days` (default 5) a
healthy verdict becomes insufficient data and the gate holds, while a degraded
one still halts ([ADR-0070](./0070-vitals-health-verdict-and-exit-71.md),
amendment of 2027-01-01).

A run on unchanged data and an unchanged fraction writes nothing: a hold
writes nothing by definition, a release the gate halted or completed is no
longer in progress (exit `30`, below), and a capped ladder holds at its top.

Considered: deriving the target step from the number of consecutive healthy
days, which would make a re-run on the same day a no-op whatever the schedule.
Rejected for this slice: it needs a multi-day reading that `vitals health`
does not do, and it changes the verdict the PRD asked to reuse.

### Exit codes

| Outcome | Exit | Diagnostic code |
|---|---|---|
| healthy: advanced, completed, or held at the top of the ladder | `0` | |
| degraded: halted (or would halt, under `--dry-run`) | `70` | `FINDINGS_PRESENT` |
| insufficient data, or no vitals later than `--last-step-date`: held, nothing written | `71` | `INSUFFICIENT_DATA` |
| no release in progress, including one the gate halted or completed | `30` | |
| degraded, but the halt failed | that of the failure (`40` for a 5xx) | that of the failure |
| two releases in progress, a pinned Edit (under `--dry-run` too), or the release changed before the write | `60` | |
| production without `--confirm` | `3` | `SAFETY_FLAG_REQUIRED` |

- **The exit is the verdict, as in `vitals health`**, so a CI author learns one
  mapping, and a dry run branches exactly as the live run would. The report
  goes to stdout before a non-zero exit.
- **`70` for a halt.** The catalog defined `70` for a read-only check. A halt
  is a write, but the outcome a caller branches on is the same: the check
  completed, the release is degraded, a human should look. `0` would hide a
  halt from a CI step that only reads the status; a new code would split one
  verdict across two numbers. The catalog wording of `70` and `71` drops
  "read-only" and names the gate; the codes, their retryable bits and what a
  caller does with them do not change
  ([ADR-0044](./0044-structured-diagnostic-codes.md)).
- **`30` once nothing is in progress**, as `vitals health` and
  `releases rollout` do on a track with nothing to operate on. A scheduled job
  that runs after the gate halted or completed the release fails visibly
  until a human resumes it or a new release starts. The guide does not treat
  `30` as "nothing to gate": a wrong `--package` or `--track` gets a 404 from
  Play, which also exits `30`, so a job reading `30` as success would go green
  without ever reading the track. Exit `0` was rejected for the same reason.

### A halt that fails

A degraded release whose halt fails is the worst outcome the gate can meet,
and a bare `40 UPSTREAM_UNAVAILABLE` hides it. The exit code stays the
failure's: `70` says the halt went through, and a caller that retries on `40`
must still see `40`. The verdict travels beside it instead:

- **stdout carries the gate document**, not the bare error envelope: `health`
  and `decision` as usual, `haltState`, and `error`, the envelope's object
  ([ADR-0023](./0023-json-error-envelope.md)) under the same key, so a consumer
  reading `.error.code` or `.error.retryable` finds it where it was.
- **`haltState`** is present whenever a live run decided to halt: `applied`,
  `not_applied` (the failure proves the halt is not live: no Edit, a failed
  `tracks.update`, a rejected commit, a release that moved), or `unknown`. A
  commit that failed after it was sent (`COMMIT_OUTCOME_UNKNOWN`,
  [ADR-0058](./0058-api-failure-classification.md)) is `unknown`: calling it
  not applied would send someone to halt a release that may be halted already.
- **stderr names the release, the rate over its threshold and the failure**,
  and says the release is still served, except when it changed since the
  verdict: the gate no longer knows its state then.
- A failed advance or completion keeps the plain envelope: the release is
  healthy and stays where it was.

### Write safety

- **On production every live run needs `--confirm`** (exit `3`, before any
  call). The verdict is unknown until the vitals are read, and a healthy one
  reaches more users, so the gate asks once, up front, even for a run that
  ends in a halt.
- **`GPLAY_READONLY` refuses the live run and lets `--dry-run` through**
  (`kernel.MarkMutating`, [ADR-0024](./0024-readonly-environment-policy.md)).
- **`--dry-run` reads, then writes nothing.** Unlike the offline `--dry-run`
  of `releases rollout`, it reads the track and the vitals, since an offline
  gate has nothing to decide on, and prints the transition through the
  orchestrator's plan path ([ADR-0052](./0052-release-transition-plan.md)):
  read-only Edits only, no `tracks.update`, no commit. There is no separate
  `--plan` flag. Its JSON carries `requires` (`["confirm"]` on production,
  [ADR-0017](./0017-write-safety-and-agent-resolvable-refusals.md)).
- **A pinned explicit Edit is refused** (exit `60`), before any call and
  under `--dry-run` too. The gate judges the live track; staging its write in
  an Edit committed later would act on a state the verdict never saw. A dry
  run refuses it as well, so it exits as the live run would, and so it opens
  no Edit beside the pinned one ([ADR-0059](./0059-edit-lifecycle-implementation.md)).

### A change between the verdict and the write

The verdict reads the track in one read-only Edit; the write opens another.
Inside the write, the orchestrator checks the release it re-reads against the
one judged (`StateOpts.Expect`): if it is no longer `inProgress` at the judged
`userFraction` with the judged set of versionCodes, nothing is written and the
run exits `60`. A release renamed or replaced in between (the orchestrator
finds no release with the judged name and first versionCode) also exits `60`
on the write path; a release missing before the verdict stays `30`. A halt made in the
Play Console between the two is never undone.

### Output

`--output json` is a gplay-owned document, since the run composes several
calls ([ADR-0003](./0003-json-passthrough.md) has no single body to mirror):
`dryRun`, `steps` (as fractions), `lastStepDate` when given, `decision` (`action`, `fromUserFraction`,
`toUserFraction`, `reason`), `health` (the `vitals health` report verbatim),
`plan` under `--dry-run` or `result` after a write, `requires`, and, for a live
halt, `haltState`, with `error` when it failed. The table
prints the `vitals health` report, a `decision:` line, then the transition
the way `releases rollout` prints it.

## Consequences

- A gated rollout is one scheduled CI job; the website guide
  "Vitals-gated rollout" shows it.
- `healthcmd` exports `Evaluate`, `Validate`, `Outcome` and `BindFlags`;
  `vitals health` keeps its flags, output and verdict rules.
- `orchestrator.StateOpts` gains `Expect`, a precondition on the target
  release checked inside the Edit; the existing commands leave it nil.
- A run costs two read-only Edits under `--dry-run` (verdict, plan) and one
  read-only Edit plus one committed Edit live, besides the vitals reads of
  ADR-0070.
