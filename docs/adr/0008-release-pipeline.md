# Release pipeline: release-please owns versioning, GoReleaser owns artifacts

gplay cuts releases by composing two tools that own different stages of the
pipeline:

- **release-please** decides the next version from Conventional Commits,
  regenerates `CHANGELOG.md`, and maintains a rolling "release" PR. Merging
  that PR creates the `vX.Y.Z` tag and the GitHub Release.
- **GoReleaser** builds the multi-platform binaries, archives, checksums,
  SBOMs and the cosign signature, and publishes them to that release plus the
  Homebrew tap.

The two never overlap except on one point — both can create a GitHub Release —
which is resolved by `release.mode: keep-existing` in `.goreleaser.yaml`:
release-please creates the release with its changelog body, GoReleaser only
attaches artifacts without touching that body. Ordering is guaranteed by the
`needs:` dependency in `.github/workflows/release-please.yml`, which calls
`release.yml` as a reusable workflow once a release is cut.

## Status

accepted

amended (2026-11-20): implementation decisions moved from code comments

amended (2026-12-09): the release stays a draft until its artifacts are attached (#1022)

## Why

1. **Separation of concerns, not redundancy.** release-please answers "what's
   the next version and what changed"; GoReleaser answers "produce and ship the
   artifacts." Neither can do the other's job — release-please cannot compile a
   Go binary, GoReleaser does not decide the semver bump or curate an
   accumulating `CHANGELOG.md`. Composing them is the documented pattern, not a
   workaround.

2. **No more hand-cut tags.** Before this, releasing meant manually editing
   `CHANGELOG.md`, running `git tag`, and pushing — with the standing risk of a
   tag/changelog desync or a forgotten bump. Now the human action is "merge the
   release PR." This was the single manual step worth automating; the rest of
   the pipeline was already solid.

3. **Single build trigger via `workflow_call`.** release-please runs on
   `push: main` and calls `release.yml` in the same workflow run via
   `workflow_call`, gated on its `release_created` output. GoReleaser runs as a
   dependent job, not off a tag-push event, so there is exactly one build per
   release. The manual path is a `workflow_dispatch` (not an auto `push: tags`
   trigger) precisely because release-please authors tags with a GitHub App
   token (see below): an auto tag trigger would fire a second, racing GoReleaser
   run on the same tag.

4. **Bot identity via a GitHub App.** release-please uses a token minted from the
   `gplay` GitHub App (`actions/create-github-app-token`) rather than the default
   `GITHUB_TOKEN`, so the release PR, tag and commits are authored by
   `gplay[bot]`. This also removes the dependency on the "Allow GitHub Actions to
   create and approve pull requests" repo setting, since the App token is not the
   `GITHUB_TOKEN`. (The Homebrew tap still needs its existing
   `HOMEBREW_TAP_GITHUB_TOKEN`; the App needs `GPLAY_APP_ID` + `GPLAY_APP_PRIVATE_KEY`.)

5. **Supply-chain provenance at no marginal cost.** Once GoReleaser owns the
   build, signing checksums with keyless cosign (OIDC, `id-token: write`) and
   emitting an SPDX SBOM per archive is a few lines of config. gplay's pitch is
   that third-party CI pipelines pull the binary; signed checksums and an SBOM
   are what let those consumers verify what they run.

## What we lose

- **Two configs instead of one.** `release-please-config.json` +
  `.release-please-manifest.json` for versioning, `.goreleaser.yaml` for
  artifacts. The cognitive cost is real but bounded — each file owns one stage.
- **An implicit ordering dependency.** GoReleaser must run after release-please
  created the release, or it would create one with GitHub-native notes instead
  of the curated changelog. The `needs:` edge enforces this; breaking it would
  silently degrade the release body, not fail loudly.
- **The manual path no longer gets the curated changelog.** Running the
  `workflow_dispatch` escape hatch on a tag still builds and publishes, but
  produces GoReleaser's own release header, since release-please isn't in that
  loop.

## Versioning strategy

gplay follows plain semver from release-please's Conventional Commit reading:
`fix:` bumps patch, `feat:` bumps the minor, and a breaking change (`!` or a
`BREAKING CHANGE:` footer) bumps the **major**.

> **Correction (2026-08, ADR-0042).** This section previously claimed that
> breaking changes bump the *minor* rather than the major while in `0.y.z`, and
> that this was release-please's default needing no config. Both halves were
> wrong: that behavior requires `bump-minor-pre-major: true`, which
> [`release-please-config.json`](../../release-please-config.json) never set. The
> first `fix!` the repo ever merged ([#410](https://github.com/PollyGlot/google-play-cli/issues/410))
> therefore computed `1.0.0` straight from `0.18.0`. The correction is recorded
> rather than silently edited because that bump is what triggered the GA
> decision.

What `1.0` promises is **not** owned by this ADR: the Public contract, its
carve-outs, and the per-command stability labels live in
[ADR-0010](0010-versioning-public-contract-and-ga.md) and
[ADR-0042](0042-one-zero-ga-and-stability-label-mechanism.md). In particular,
the "JSON output shapes" this section once listed among what `1.0` freezes is
too strong — ADR-0010 §2 refines it to "json stays passthrough"
([ADR-0003](0003-json-passthrough.md)).

Versions never reset or move backward: every tool that resolves "latest"
(`go install @latest`, Homebrew, release-please) orders by semver, so a lower
version would rank below existing releases and be invisible.

## Considered Options

- **GoReleaser alone, manual tags** — rejected. Keeps the manual `git tag` +
  changelog step this ADR exists to remove. Fine for a project that releases
  rarely; gplay ships per-PR often enough that the automation pays off.
- **GoReleaser alone with its commit-grouped changelog (or git-cliff)** —
  rejected. Improves release notes without a second orchestrator, but still
  leaves the version-bump decision and tagging manual.
- **release-please alone** — impossible. It cannot build Go binaries, archives,
  the Homebrew formula, SBOMs, or signatures. GoReleaser is not optional.
- **Resetting to `0.0.x`** — rejected. Violates monotonic semver; `@latest`
  resolution would keep pointing at the higher existing `0.1.0-alpha.2`.

## How this shows up to users

The release badge (`shields.io/github/v/release`) and the `gplay version`
output (ldflags-stamped) update automatically; nothing in the README hardcodes
a version. End users see signed checksums and an SBOM attached to each release,
and a `CHANGELOG.md` that reads cleanly because it is generated from
Conventional Commit subjects — which is why [CONTRIBUTING.md](../../CONTRIBUTING.md)
asks for them.

## Implementation notes

- **The release is published only once its artifacts are attached (#1022).**
  release-please used to publish the release, marked latest, as soon as the
  release PR merged; GoReleaser then took minutes to upload the archives, and
  every installer resolving `latest` (`gplay.sh/install`, `setup-gplay`) failed
  in that window (seen on v2.9.0). release-please now creates the release as a
  draft with its tag (`draft` and `force-tag-creation` in
  `release-please-config.json`), and GoReleaser fills that draft
  (`release.use_existing_draft`, found by its `v<version>` name) and publishes
  it last (`release.draft: false`). The jobs that read the release by tag
  (contributors, announce) already `needs:` GoReleaser, so they see it
  published. GoReleaser publishes with `GITHUB_TOKEN`, whose events start no
  workflow, so `deploy-site.yml` no longer listens to `release: published`: the
  release commit touches `website/` (release-please `extra-files`) and deploys
  through its CI run. Cost: with `use_existing_draft`, GoReleaser looks only
  for a draft, so a `workflow_dispatch` replay on a release that is already
  published fails with "already exists" instead of updating it; re-run the
  failed job instead, or turn the release back into a draft first.
  `release.replace_existing_artifacts` lets that replay, and a re-run after a
  partial upload, overwrite the assets the draft already holds instead of
  failing on a duplicate.

- **A job that calls a local reusable workflow grants at least what the
  called jobs request.** GitHub rejects an under-granting call at startup
  (`startup_failure`), on every push and before any `if:` is evaluated, and
  actionlint does not see it. It broke the release call twice
  (`attestations: write`, then `packages: write`, #659, #674), so a test in
  `internal/workflowgate` compares the caller's grant with every called job's
  request.
- **`version`, `commit` and `date` in `cmd/gplay` are set by GoReleaser's
  `-ldflags`**, and the linker ignores an `-X` aimed at a name that no longer
  exists, so renaming them silently drops the injected values.
  `go install <module>@<tag>` skips those ldflags, so gplay falls back to
  `debug.BuildInfo`: `Main.Version` for the version, the
  `vcs.*` settings for commit and time. Injected values win when present, so
  release and Homebrew builds are unaffected, and BuildInfo's `(devel)` (an
  unversioned local build) is ignored as no version at all.
