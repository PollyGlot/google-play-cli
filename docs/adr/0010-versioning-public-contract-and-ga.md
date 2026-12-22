# v1.0 is a stability boundary, not a feature checklist: a granular public contract gated by stability labels

## Status

accepted; amended (2026-11-20): implementation decisions moved from code
comments; amended (2026-12-22): how a change picks its version, and milestones
named after a release line (the "No GitHub milestones" decision below is
withdrawn)

[ADR-0008](0008-release-pipeline.md) owns the *mechanics* of versioning —
release-please decides the bump from Conventional Commits, GoReleaser ships the
artifacts — and states the `0.x` semver rule. This ADR pins the *policy* layered
on top: what `v1.0` actually promises, how that promise is scoped, and how the
project communicates maturity before and after it.

The decisions:

- **No GitHub milestones.** Versioning is owned end-to-end by
  release-please/SemVer from commit history. Scope is grouped by PRD issues and
  `type:*` / `area:*` labels, not by version-named milestones. Version-named
  milestones drift out of sync with auto-computed versions and rot: the known
  failure mode is a graveyard of stale `0.2x`–`0.3x` milestones on a project
  already shipping `1.6.x`.
- **Two maturity states, communicated explicitly.** *Public preview* (`v0.x`):
  publicly installable, an invitation to test, breaking changes still possible.
  *GA* (`v1.0`+): the Public contract is in force.
- **`v1.0` freezes the current MVP surface** (auth, apps, releases, tracks,
  reviews) — it does **not** wait for Fastlane `supply` parity. Metadata,
  vitals, and subscriptions are additive and ship in `1.x` without a major bump.
- **The Public contract is granular, scoped by stability labels**, not a
  monolithic freeze:
  - no label = part of the Public contract (frozen; breaking = major bump)
  - `[experimental]` = shipped but outside the contract, free to evolve
  - `DEPRECATED:` = a compatibility path kept during a migration
- **What the Public contract covers vs excludes:**
  - **Covered:** command and flag names + semantics, exit codes, config schema
    and resolution precedence, Account resolution precedence, and the guarantee
    that `--output json` stays API-passthrough.
  - **Excluded:** the `table` / `markdown` layouts (human views), the *fields*
    inside the passthrough JSON (owned by the Google Play Developer API, see
    [ADR-0003](0003-json-passthrough.md)), and stderr / log wording.
- **CLI `v1.0` and the companion skills launch jointly, version independently.**
  GA ships the CLI plus a v1 skill set (`gplay-setup`, `gplay-release-flow`,
  `gplay-reviews`, `gplay-tracks`) because the agent-first story is the
  differentiation — but each repo keeps its own SemVer.

## Why

1. **A stability promise, not a feature count.** `v1.0` answers "can I depend on
   this in CI without it breaking under me," not "does it do everything Fastlane
   does." Coupling the major bump to feature breadth means it never ships; a
   focused, honest 1.0 ("the core release loop, frozen") is more credible than a
   1.0 that waits for parity with a ten-year-old tool.

2. **The passthrough carve-out keeps the promise honest.** ADR-0008 loosely
   listed "JSON output shapes" among what `1.0` freezes; that is too strong and
   this ADR **refines that line**. Under [ADR-0003](0003-json-passthrough.md),
   `--output json` is the Google response verbatim — Google can change a field
   tomorrow. gplay can only promise *that json stays passthrough* (no envelope),
   not the field shape. Promising what you do not control is a broken promise
   waiting to happen.

3. **Stability labels let surface ship before it is frozen.** A monolithic
   freeze forces a false choice: delay 1.0 until every command is certain, or
   over-promise on the shaky ones. Per-command labels give an escape hatch and
   resolve the `tracks` read-only case cleanly — ship `tracks list`/`status`
   stable now, ship any future write subcommands `[experimental]` first, then
   graduate them.

4. **Joint launch carries the differentiation.** gplay's pitch is "native Go +
   agent-first + companion skills." A GA moment that is "just a CLI" leaves the
   differentiating story on the table. Versioning the two repos independently
   keeps the launch coupled without making the CLI's stability hostage to the
   skills repo's version number.

5. **Dropping milestones removes double-bookkeeping.** A PRD issue already groups
   its slices and closes when they are all done; a version-named milestone on top
   of that is a second ledger that release-please's auto-versioning immediately
   contradicts (it bumped to `0.2.0` while the "v0.1.0 — MVP" milestone was still
   the scope). One source of truth — commits for versions, issues for scope.

## What we lose

- **No at-a-glance "% to GA" bar** that a milestone gave for free. Replaced by a
  tracking issue (#98) plus a readiness checklist. Less visual, but it does not
  rot the way version-named milestones do.
- **A verb-rename debt to pay before 1.0.** Freezing the surface means the verb
  vocabulary must be made consistent first — today `apps info` inspects one app
  but `auth status` / `tracks status` inspect one of those, two verbs for one
  gesture. Renaming after the freeze is a breaking change. Tracked in #98.
- **Coupling the GA moment to a second repo.** The skills repo must be
  bootstrapped (#53) for the joint launch; if it slips, the launch slips. The
  independent versioning bounds the blast radius, but the dependency is real.

## Considered Options

- **Monolithic freeze at 1.0** — rejected. All-or-nothing forces either delaying
  1.0 until every command is certain or over-promising on shaky ones. Stability
  labels give a per-command escape hatch instead.
- **`1.0` = Fastlane `supply` parity** (wait for metadata/listings sync) —
  rejected. Couples a stability promise to feature breadth, so 1.0 never ships.
  Metadata is additive and lands in `1.x`.
- **Keep version-named milestones, align them by hand** — rejected. Fights
  release-please; the stale-milestone graveyard above is the cautionary tale.
- **Ship CLI `1.0` alone, skills later** — rejected as the default. Workable, but
  the GA announcement loses the agent-first story that differentiates gplay.

## How this shows up to users

`gplay --help` and each subcommand's help carry the stability label (none /
`[experimental]` / `DEPRECATED:`), so a CI author can judge what is safe to
depend on before wiring it into a pipeline. A `migrate-to-1-0` guide will
document any surface that changes at the boundary. The README's preview banner
states the current maturity state; the version badge stays dynamic and no
version is hardcoded anywhere — including marketing images, whose terminal title
bar no longer carries a version string (consistent with ADR-0008's "nothing in
the README hardcodes a version").

## Implementation notes

- **A gplay-authored JSON shape grows only by omitted-when-empty fields.** A
  field added to a shape gplay defines (a `--dry-run` preview, say) appears
  only when it carries information, so every existing invocation keeps its
  bytes: `releases upload` gained `uploadedVersionCodes` and
  `retainedVersionCodes` for several artifacts or retained codes, and the
  single-artifact shape stayed byte-identical (#666).
- **The command, not the orchestrator, decides what joins a shape.** The
  orchestrator's result keeps such fields out of its own JSON encoding; each
  command chooses what enters its Public output, so a field added for a table
  view never leaks into a frozen JSON shape by accident.
- **A PR that takes something out of the frozen surface must say so.**
  `scripts/contract-gate.sh` diffs `cmd/gplay/testdata/surface.golden`, whose
  lines each start with their stability. A removed `frozen` line breaks the
  Public contract: a renamed or dropped flag, a changed default or type (a
  modification is a removal plus an addition), a removed leaf, an exit code.
  Such a PR carries a breaking marker in its title (`feat!:`,
  `fix(scope)!:`, which release-please reads as a major bump) or names the
  ADR that decides the change (`ADR-NNNN` in its body).
- **A pure addition to the frozen surface passes.** A new flag, a new frozen
  leaf or a graduation from experimental adds only `+frozen` lines. This ADR
  promises not to break anything, not to add nothing, and a `feat!` there
  would bump the major for nothing. The gate lists the additions as a notice
  so the reviewer still sees what joins the frozen surface. Experimental lines
  never trip it.
- **The PR title and body reach the gate through the environment**, never
  interpolated into a workflow `run:` block: they are attacker-controlled
  text, and the gate only ever matches them with `grep`.

## Amendment (2026-12-22): how a change picks its version

release-please turns PR titles into a version, but nothing said which title a
change deserves, nor when a third major is justified.

1. **The PR title follows the effect on a user's script**, by the table in
   [CONTRIBUTING.md](../../CONTRIBUTING.md#commit-messages). A frozen command
   that starts refusing an input it accepted is a break, even when the refusal
   is an improvement. It warns in 2.x and refuses in the next major. The
   exception is an input whose accepted result was corrupt or unsafe, such as
   release notes published with broken characters: that is a bug.
2. **Minors have no ceiling.** 2.10.0 follows 2.9.x. A minor is never promoted
   to a major for its size or for an announcement.
3. **3.0.0 has a trigger, not a date**: a break of the Public contract that
   cannot be avoided. The other pending breaks ship with it. Each one is
   announced by a warning in a published 2.x release at least 90 days before,
   and the release carries its migration guide. This replaces, for majors after
   2.0.0, the "no deprecation alias" rule of
   [ADR-0048](0048-v2-release-train.md). A major also changes the Go module
   path, hence the `go install` command.
4. **Fixes go out before features.** There is one line, `main`, and no
   maintenance branch: a single merged `feat` turns the pending release into a
   minor. Fixes meant for a patch are released before the first `feat` merges.
5. **Milestones name a release line** (`2.9.x`, `2.10`, `3.0`) and order the
   work. release-please still decides the number. When the two disagree, rename
   the milestone; close it once its line has shipped, which is what the stale
   milestones of 0.x lacked.
6. **The maintainer can override the bot.** Merging the release PR decides when
   a version ships. A `Release-As: X.Y.Z` footer at the end of a PR body forces
   the number, since a squash commit takes the PR body. A
   `BEGIN_COMMIT_OVERRIDE` / `END_COMMIT_OVERRIDE` block added to the body of a
   merged PR corrects its type or changelog line. For the same reason, never
   start a line of a PR body with `BREAKING CHANGE:` unless it is one.
