# ADR-0070: `vitals health`, a read-only release verdict, and exit 71

## Status

accepted (2026-12-06), amended 2027-01-01 (a healthy verdict needs a recent
day, [#1001](https://github.com/PollyGlot/google-play-cli/issues/1001), at the
end)

## Context

PRD [#980](https://github.com/PollyGlot/google-play-cli/issues/980) ties a staged
rollout to its vitals: a stateless command, run from a CI schedule, decides
whether the release in progress on a track should advance, hold or halt.
Slice [#981](https://github.com/PollyGlot/google-play-cli/issues/981) is the
read-only half: a verdict, healthy, degraded or insufficient data, each with
its own exit code so a CI step can branch without parsing JSON. Acting on the
verdict is [#982](https://github.com/PollyGlot/google-play-cli/issues/982).

Four questions had no precedent: where the command lives, which data it
judges, what it compares that data with, and which exit codes carry the three
verdicts.

## Decision

### Name and place: `vitals health`

- **Under `vitals`, not `releases`.** It writes nothing, and `vitals` is the
  read-only namespace ([ADR-0027](./0027-vitals-second-service-scope-readonly.md));
  `releases` holds the commands that move a rollout, where #982 belongs.
  GLOSSARY's **Mapping** entry draws the same line from the other side.
- **A noun, like its siblings.** The `vitals` leaves are verb-less reads named
  after what they report (`crashes`, `anr`, `anomalies`, `releases`); `health`
  names the verdict it reports. `status` is reserved for session state with no
  addressed resource ([ADR-0019](./0019-canonical-verb-vocabulary.md)), and
  `view` would claim a resource Play stores, which a verdict is not.
- **`[experimental]`** ([ADR-0042](./0042-one-zero-ga-and-stability-label-mechanism.md)):
  the minimum-users default and the window may still move once #982 runs it.

### The release and its two scopes

- **The release judged is the one with status `inProgress` on `--track`**,
  read through `edits.tracks.get` inside a read-only Edit. The Reporting API's
  `fetchReleaseFilterOptions` lists serving releases but not their status, so
  it cannot tell a completed release from the one rolling out next to it.
- **The command needs both scopes.** It carries the Reporting scope of every
  `vitals` leaf and mints its own androidpublisher client for the track read,
  the pattern `apps audit` set for the opposite pairing
  ([ADR-0067](./0067-apps-audit.md)).
- **No release in progress is exit `30`, not a verdict**, like
  `releases rollout` on a track with nothing to operate on: there is no rollout
  to gate. Two releases in progress, which Play should never return, is exit
  `60`, an ambiguous target.

### The data judged

- **The user-perceived crash rate and the user-perceived ANR rate**, the two
  stability core vitals, from `crashrate` and `anrrate`.
- **One DAILY row, the freshest complete day** the metric set's freshness
  reports, sliced by `versionCode` and kept to the release's versionCodes. A
  daily rate reacts to a rollout within a day of data; the 7- and 28-day
  user-weighted variants would dilute a new release with its predecessor's
  days. `distinctUsers` comes from the same row, because Google warns against
  summing it across days.
- **Each versionCode of the release is judged on its own**, one reading per
  metric and versionCode, never averaged. A release can keep a versionCode
  from an earlier one; a user-weighted average would let its healthy users
  hide a new versionCode that is broken or not yet reported, and the
  multiply-then-divide would also push a rate equal to its threshold just
  above it. The release is degraded if any versionCode is, insufficient data
  if any versionCode lacks data or has fewer than `--min-users` distinct
  users, and healthy only when every versionCode is.

### Thresholds

Play's overall bad-behavior thresholds are the defaults: user-perceived crash
rate **1.09%**, user-perceived ANR rate **0.47%**, read on 2026-12-06 from
<https://developer.android.com/topic/performance/vitals> ("What are the bad
behavior thresholds?"). Play evaluates them over a 28-day average; this command
compares one day with them, which reacts to a rollout within a day but can read
higher or lower than the 28-day average.
The per-device thresholds (8% per phone model) are out of scope.

`--crash-threshold` and `--anr-threshold` override them, as a fraction
(`0.0109`) or a percentage (`1.09%`). The report names each threshold and its
source (`play` or `flag`), so a reader never has to guess which applied.

**Insufficient data** is a rate with no row for the release yet, or one resting
on fewer than `--min-users` distinct users (default 1000, a gplay choice, not a
Google figure: below it one crashing user moves the rate by a tenth of the
crash threshold). The floor applies to Play's `distinctUsers`, which Play
rounds to the nearest multiple of 10, 100, 1,000 or 1,000,000, so a count just
under the floor can round up to it. A metric set whose freshness reports no
DAILY day is insufficient data too, without a query, and a present rate whose
decimal is empty is 0, as `google.type.Decimal` defines it. The release verdict is degraded if any rate is degraded,
otherwise insufficient data if any rate is, otherwise healthy: a breach backed
by enough users stands even when the other metric has no data.

### Exit codes

| Verdict | Exit | Diagnostic code |
|---|---|---|
| healthy | `0` | |
| degraded | `70` | `FINDINGS_PRESENT` |
| insufficient data | `71` (new) | `INSUFFICIENT_DATA` (new) |

- **Degraded reuses `70`.** DESIGN §9 defines it as a read-only check that
  completed and found something worth acting on, with the report complete on
  stdout; a breached threshold is exactly that.
- **Insufficient data earns `71`.** No existing code fits: `0` would let a
  gate advance on no evidence, `70` would make a CI step halt a rollout that
  only lacks data, and `60` reads as a conflict that blocked the command. It
  sits next to `70` in the same family: the check ran, every call succeeded,
  the report is on stdout, and it is not an error. Its `retryable` bit is
  false: vitals refresh daily, so an immediate retry cannot change the answer;
  the next scheduled run can.
- **The report is rendered before the non-zero exit**, as `apps audit` does,
  so the JSON envelope is not written over it.

### Output

The JSON is a gplay-owned document (package, track, release, verdict,
`minDistinctUsers`, and one reading per metric and versionCode with its
value, distinct users, threshold with source, window and verdict; a release
that lists no versionCode has no reading and is insufficient data), since it composes several API calls and
[ADR-0003](./0003-json-passthrough.md) has no single body to mirror.

## Consequences

- Exit `71` and `INSUFFICIENT_DATA` join the frozen catalog
  ([ADR-0044](./0044-structured-diagnostic-codes.md)); a later check command
  with the same "could not decide yet" outcome reuses them.
- A run costs an Edit open and discard, one `tracks.get`, and for each metric
  set one freshness read and one query.
- The numbers are the Reporting API's daily user-perceived rates. They should
  match the Console's daily rate for the same version filter, not its 28-day
  overview, but no live comparison has confirmed it yet (#930 compared
  `crashRate` only).

## Amendment (2027-01-01, #1001): a healthy verdict needs a recent day

"The freshest complete day" had no bound on its age. If Play stopped refreshing
the vitals, `vitals health` went on answering healthy from the same old day, and
a scheduled `releases gate` went on advancing the rollout on it.

- **`--max-age-days`, default 5, on both commands.** The age is the number of
  calendar days between the day judged and today, in the time zone of the metric
  set. Google publishes no delay for the DAILY period, only that it lags behind
  HOURLY, so 5 is a gplay choice: it lets a day or two of usual delay and a few
  more of a late refresh through.
- **Past the limit, a rate that would be healthy is insufficient data** (exit
  `71`), and the message names the day, its age and the limit.
- **A degraded rate stays degraded.** An old breach backed by enough users is
  still evidence against the release, and halting reduces exposure.
- **The age is always shown**: an `AGE` column, `window.ageDays`, `maxAgeDays`,
  and `stale` on a rate the limit set aside.
- Without a time zone database (a bare Windows machine), the day is counted at
  UTC-8. Play's only supported zone is America/Los_Angeles, so this is off by
  one hour at most.
