# 1.0 GA: freeze what is proven, label the rest — the stability mechanism that makes the Public contract enforceable

## Status

accepted; amended 2026-10-12 (per-flag label) and 2026-12-05 (no GA label), see
the amendments at the end

amended (2026-11-20): implementation decisions moved from code comments

## Context

[ADR-0010](./0010-versioning-public-contract-and-ga.md) settled the *policy* of
`v1.0` back in May 2026: a stability promise rather than a feature checklist, a
granular contract scoped by per-command stability labels, and a `1.0` that
freezes the proven surface without waiting for Fastlane parity. What it never
got was a *mechanism*. The labels existed as hand-written `[experimental]`
prefixes copy-pasted into 35 command files — a convention, not a registry:
nothing could read it, nothing enforced it, and nothing failed when a new
command shipped without one.

The trigger for cutting `1.0` was not a decision. [#410](https://github.com/PollyGlot/google-play-cli/issues/410)
landed as a `fix!` (missing `--confirm` refusals exit 3, not 2) and
release-please computed `1.0.0`, because — contrary to what
[ADR-0008](./0008-release-pipeline.md) §versioning claimed — a breaking change
in `0.y.z` bumps the **major** unless `bump-minor-pre-major` is set, which this
repo never set. That surfaced the real question: is the project ready for the
promise the version number implies?

The state at the time of the cut:

- **~114 of ~159 admin methods shipped** across 21 namespaces
  ([COVERAGE.md](../COVERAGE.md)), including the whole MVP surface ADR-0010
  named as the freeze target.
- **Everything still unbuilt is additive** — new namespaces (`appstore`,
  `appstorecatalog`), not changes to existing commands. `1.x` absorbs them.
- **The verb vocabulary was settled** in [ADR-0019](./0019-canonical-verb-vocabulary.md)
  and is enforced by `verb-gate` — the rename debt ADR-0010 flagged as owed
  before the freeze is paid.
- **But the newest surface is days old.** The declarative monetization catalog
  ([ADR-0041](./0041-declarative-monetization-catalog.md)) shipped in `v0.18.0`
  on 2026-07-29, three days before the cut, and exposes a file schema and a
  reconciliation model as contract.

Freezing all of that at once is exactly the false choice ADR-0010 rejected.

## Decision

1. **Cut `1.0.0`.** The Public contract enters force for every command not
   labelled `[experimental]`. The maturity state communicated everywhere
   (README, website, badges) moves from *public preview* to *GA*.

2. **The stability label becomes a cobra annotation, not a string convention.**
   `kernel.Experimental(cmd)` sets `gplay.stability=experimental`, decorates the
   command's `Short` and `Long`, and walks the subtree so one call covers a
   namespace. `kernel.IsExperimental(cmd)` reads it back, walking up the parent
   chain so a subcommand can never be more stable than its namespace. This is
   the same shape as `MarkMutating` (ADR-0024) and `WithScope` (#49): declared
   once per command at registration in `cmd/gplay/main.go`, read in one place.

3. **Absence of a label means frozen.** Forgetting to label over-promises
   rather than under-promises — the failure mode a user can plan around.

4. **The classification is pinned by an exhaustive test.**
   `TestStabilityRegistry_pinsPublicContract` walks every runnable leaf of the
   real command tree and fails on any leaf that is not explicitly classified.
   A new command cannot join the frozen contract by omission.

5. **What ships `[experimental]` at 1.0:** `schema`, `orders`, `subscriptions`,
   `iap`, `games`, `recovery`, `device-tiers`, `customapps`, `releases sharing`,
   `releases expansion-files`, `releases generated`, and `reviews history`.
   Everything else is frozen. The criterion applied to each: *would a change to
   this command's flags or semantics justify a major bump six months from now?*
   Where the honest answer was "we would want to change it", it is labelled.

6. **Sub-feature labels stay prose.** APK upload on `releases upload`, the icon
   fields on `apps view`, and `--type` on `metadata images list` are
   experimental *parts* of frozen commands. A command-level annotation cannot
   express that, and inventing a flag-level one for three cases is not worth the
   machinery — they stay marked in the help text.

7. **Graduation is additive.** Dropping the label is not a breaking change and
   ships in a normal minor. The reverse never happens: a frozen command that
   must change is a major bump.

## Why

1. **A contract nobody can verify is not a contract.** The hand-written
   convention had no reader. `gplay orders` carried the marker in its `Short`
   while `orders` was, as far as any tooling could tell, frozen. One annotation
   plus one exhaustive test turns a copy-paste habit into something CI enforces.

2. **The label is what makes 1.0 honest rather than premature.** Without it the
   choice is to freeze a three-day-old file schema or to delay GA for months.
   With it, gplay can promise the release loop — the thing people actually wire
   into CI — while keeping the commerce continent free to move.

3. **Freezing the proven surface costs nothing and signals a lot.** `auth`,
   `apps`, `releases`, `tracks`, `reviews`, `metadata`, `team`, `compliance`
   have not changed shape in months. The promise merely states what is already
   true, and `0.x` was actively telling CI authors not to depend on it.

4. **The trigger being mechanical does not make the timing wrong.** The
   exit-code fix that forced the major is itself evidence the contract had
   started to matter: it was worth breaking precisely because callers branch on
   exit codes.

## What we lose

- **No dogfooding evidence behind the promise.** ADR-0010's readiness checklist
  (#98) wanted N releases through a real Android CI first. That box is not
  ticked; the repo has 5 stars and no external CI using it, so waiting would not
  have produced the evidence either. The label is the mitigation: the surfaces
  most likely to be wrong are the ones not being promised.
- **A wide experimental surface at GA.** Twelve namespaces ship unfrozen, which
  is a lot for a `1.0` and reads as hedging. The alternative — freezing them —
  is a promise that would be broken.
- **A graduation backlog.** Each experimental namespace now owes a decision
  later, tracked nowhere except this ADR and the registry test.

## Considered Options

- **Ship `1.0.0` as-is, freezing everything** — rejected. It would freeze the
  monetization catalog three days after it shipped, and the one-way `--migrate`
  promotion with it.
- **Set `bump-minor-pre-major: true`, cut `0.19.0`, plan GA later** — rejected,
  but it is the honest fallback if the labels are judged insufficient. It
  postpones a decision the surface is otherwise ready for, and "later" has no
  trigger that `0.x` will ever produce.
- **A flag-level stability annotation** — rejected as premature. Three
  sub-features need it today; prose covers them.
- **Wait for the `appstore` / `appstorecatalog` surfaces** — rejected. Both are
  new namespaces, purely additive, and land in `1.x` without a major bump.

## How this shows up to users

`--help` carries the label at every level: an experimental namespace is tagged
in its parent's command list, and its own help opens with a notice stating the
consequence — flags and behavior may change in any release, pin an exact release
if you depend on it in CI. The website documents the contract in
`docs/concepts/stability`, and `docs/guides/migrate-to-1-0` covers the single
breaking change at the boundary (exit 2 → 3 on missing `--confirm`).

## Amendment (2026-10-12): one flag can be experimental on a frozen command

Decision 2 labels whole commands. A young sub-feature that rides an existing
frozen command (`releases upload --externally-hosted`, #546) had no honest
label: its flag sat in the surface golden as `frozen`, so its first reshaping
would have read as a contract break.

`kernel.ExperimentalFlag(cmd, name)` sets the same `gplay.stability`
annotation on one flag and prefixes its usage with the `[experimental]` tag;
`kernel.IsExperimentalFlag` reads it back (an experimental command still makes
every one of its flags experimental). The surface golden writes such a flag as
`experimental flag ...`, so the contract gate lets it change while the rest of
the command stays frozen. Registering an unknown flag name panics, so a typo
cannot freeze a flag silently. Moving an existing frozen flag to experimental
rewrites a frozen golden line, which the gate still treats as a break: the
label only loosens what is born under it.

## Amendment (2026-12-05): the version shows maturity, not a GA label

Decision 1 moved the maturity shown in the README, website and badges to *GA*.
Once 1.0 shipped, "GA" said nothing a version number does not, so #969 drops
the README badge and the site chip's prefix: the release badge and `v{version}`
carry it. The Public contract itself is unchanged, and the README states it
under a neutral **Stability** heading.

## Experimental surfaces and why

Decision 5 lists what shipped `[experimental]` at 1.0; surfaces added since
were labelled at birth. Each label records what is not yet proven, which is
what graduation waits for. The registry test in `cmd/gplay` holds the
leaf-by-leaf set; the surface golden and contract tests that enforce it are
[ADR-0066](./0066-offline-test-harness.md).

| Surface | Why it is not frozen |
|---|---|
| `schema` | Its `--output json` is a projection of the index that gplay invented, not a Google resource, and the shape most likely to change. |
| `apps audit` | The report shape and the set of checks may still move. |
| `releases sharing` | Barely exercised; the shape of what it returns for a link is the likeliest part to move. |
| `releases expansion-files` | A legacy surface superseded by Play Asset Delivery, shipped for coverage rather than demand: freezing flags nobody has used buys nothing. |
| `releases generated` | The download target (file or stdout) and the variant-selection flags may move once real device-targeted APK sets go through it. |
| `releases system-apks` | Shipped for coverage, with no real preload pipeline driven through it; the `create` flags are the likeliest to move. |
| `releases artifacts` | The merged-kind table and `--kind` are new, and their columns may still move. |
| `device-tiers` | The config resource is immutable server-side: a wrong `create` shape has no in-place fix, only a new flag contract. |
| `recovery` | An incident-response surface whose three domain verbs have never been driven through a real incident. |
| `customapps` | One irreversible create against an organisation-scoped API with no read to verify the result: the surface least able to prove its shape. |
| `signing` | Enterprise-only (a self-hosted Cloud KMS key); its flag shape has never met a real KMS key. |
| `appstore` | A namespace for a persona gplay had never served, on an addressing axis (the app store package name) not yet exercised against a real enrolled app store. |
| `games` | A second Google service on its own ID space, whose draft-only write model (no publish method) may need a different command shape once a real game config runs through it. |
| `orders` | Money-moving, and the batch-versus-single shape of `view` is unproven against real support workflows. |
| `subscriptions` | The most opinionated surface: a file schema, a reconciliation model and the v2-versus-legacy choice are all contract. It graduates once a real catalog has round-tripped through `pull` then `apply`. |
| `iap` | The same exposure as `subscriptions`, plus the one-way `--migrate` promotion; the two graduate together. |
| `reviews history` | It reads CSVs from a bucket whose layout Google owns and can change without an API version; the rest of `reviews` is frozen. |
| `reports` | The columns come from CSV headers Google owns ([ADR-0050](./0050-bulk-reports-header-driven-reporting-bucket.md)). |
| `vitals releases` | Its table columns may move while the release-keyed vitals filters settle. |

## Implementation notes

- **`kernel.Experimental` runs after the group's children are added.** It
  tags every command already in the subtree, so each child shows the tag in
  its own help. A child added later is still experimental, since
  `IsExperimental` walks up the parents, but it misses the visible tag:
  registration order matters for the display, not for the contract. Labelling
  a child and then its parent does not stack two tags.
- **The experimental notice is hard-wrapped.** cobra prints `Long` verbatim,
  so an unwrapped paragraph would be the one ragged block on a help page of
  hand-wrapped text.
