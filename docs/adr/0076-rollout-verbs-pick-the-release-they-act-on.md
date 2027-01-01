# ADR-0076: a rollout verb picks the only release whose status it acts on

## Status

accepted (2027-01-01, [#1035](https://github.com/PollyGlot/google-play-cli/issues/1035))

## Context

During a staged rollout a track holds two releases: the one in progress and the
completed one that still serves everyone else. This is the ordinary state of a
production track, not a corner case. `releases halt`, `resume`, `rollout` and
`complete` refused it with exit `60` unless `--version-code` or
`--release-name` was passed, while their help and the guides showed the bare
command. The refusal was first met during an incident, by someone trying to
halt.

The refusal protected against guessing. Most of the time there is nothing to
guess: only one of the releases can be halted, or resumed.

## Decision

When several releases coexist and no selector is passed, the verb targets the
only release whose status it acts on:

| Verb | Target among several |
|---|---|
| `halt` | the only `inProgress` release |
| `resume` | the only `halted` release |
| `rollout`, `complete` | the only `inProgress` release, else the only `draft` |

- **None or two of them is still exit `60`**, with every release listed. Two
  releases in progress never fall through to a draft.
- **Halting a completed release next to a rollout in progress stays explicit.**
  A bare `halt` stops the rollout, never the release that serves everyone else.
  A halted release is never the implied target of `rollout` or `complete`.
- **The choice is said, not silent.** stderr names the release picked and the
  status that picked it, live and under `--plan`. stdout does not change.
- **A track with one release behaves as before**, whatever its status: Google
  judges the transition.
- **A selector keeps its meaning.** One that matches two releases is exit `60`;
  the status never narrows it.
- **`promote` is unchanged.** Copying a release has no status it acts on, so
  several releases on `--from` and no selector is still exit `60`.

Each transition declares the statuses it acts on next to the status it writes,
and the live path and `--plan` share the picker, so a plan cannot show another
choice than the one the write makes (ADR-0052).

## Consequences

- No script that works today changes: every case that now succeeds exited `60`.
- A script that relied on exit `60` to detect two releases must read the track.
- `releases gate` always names its target, so its behaviour does not change.
