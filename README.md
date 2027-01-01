<p align="center">
  <img src="docs/marketing/header.png" alt="gplay: standalone Go binary for the Google Play Developer API, built for CI, scripts, and AI agents" width="720" />
</p>

<p align="center">
  <a href="https://gplay.sh"><img src="https://img.shields.io/badge/website-gplay.sh-2ea44f?style=for-the-badge" alt="Website: gplay.sh"></a>
  <a href="https://github.com/PollyGlot/google-play-cli/releases"><img src="https://img.shields.io/github/v/release/PollyGlot/google-play-cli?include_prereleases&style=for-the-badge&color=blue&label=release" alt="Latest Release"></a>
  <a href="https://github.com/PollyGlot/google-play-cli/stargazers"><img src="https://img.shields.io/github/stars/PollyGlot/google-play-cli?style=for-the-badge" alt="GitHub Stars"></a>
  <img src="https://img.shields.io/badge/License-MIT-yellow?style=for-the-badge" alt="License">
</p>

# gplay

Publish to Google Play from a CI pipeline or a coding agent (Claude Code,
Codex, Cursor), without Fastlane. Shipping `supply` means shipping a Ruby
runtime in your image, output meant for humans, and generic exit codes that
turn retry logic into guesswork. `gplay` replaces it with one static binary,
nothing to install alongside it, and exit codes you can branch on.

You can drive it two ways: the raw CLI (flags, scripts, CI), or
[agent skills](#agent-skills) that run it from natural-language prompts.

## Why

- **One static Go binary.** No Ruby, no Node, no Python: one file in your CI
  image.
- **JSON is the API response.** `--output json` returns the Google Play
  Developer API response verbatim, with no envelope to learn and no zero value
  dropped. The Google docs *are* the schema docs. Output is a table on a
  terminal and JSON in pipes and CI.
- **Exit codes you can branch on.** Each class of failure has its own code, and
  a JSON error says whether a retry is safe. See
  [Built for agents](#built-for-agents).
- **Safe by default on production.** Uploading or promoting to the
  `production` track creates a `draft` release unless you pass `--complete` or
  `--staged <fraction>`, and both need `--confirm`.
  See [ADR-0002](docs/adr/0002-safe-production-defaults.md).
- **A stable contract.** A command not marked `[experimental]` in its `--help`
  keeps its name, flags, semantics, and exit codes until the next major
  version. See [Stability](#stability).

## Install

Pick `go install`, Homebrew, or the install script. Pre-built binaries for
Linux, macOS, and Windows are on the
[releases page](https://github.com/PollyGlot/google-play-cli/releases).

```bash
# go install
go install github.com/PollyGlot/google-play-cli/v2/cmd/gplay@latest

# Homebrew
brew install PollyGlot/tap/gplay

# Install script
curl -fsSL https://gplay.sh/install | sh
```

On GitHub Actions, [`PollyGlot/setup-gplay`](https://github.com/PollyGlot/setup-gplay)
installs a checksum-verified, cached gplay on Linux, macOS and Windows runners:

```yaml
- uses: PollyGlot/setup-gplay@v1
```

The install script verifies the archive's SHA-256 against the release
`checksums.txt` and **fails closed**: a missing, ambiguous, or mismatched
checksum aborts the install before anything is written, and so does a host with
no sha256 tool. Set `GPLAY_INSTALL_NO_VERIFY=1` to bypass (prints
a warning, greppable in CI). To add cosign and provenance checks on top, see
[Verify a release](#verify-a-release).

<details>
<summary>Installed gplay as a Homebrew formula before 2.0? Switch to the cask once.</summary>

The tap now ships gplay as a cask (macOS and Linux) instead of a formula, and
`brew upgrade` does not move a formula install over by itself. If
`brew list --formula gplay` finds it:

```bash
brew uninstall --formula gplay
brew install --cask PollyGlot/tap/gplay
```

Uninstall the formula first: installed side by side, the cask skips linking
`gplay` and the old formula binary stays first on your `PATH`.

</details>

## Quick start

Enable the Google Play Android Developer API once in your Google Cloud project
(**APIs & Services > Library**). Until then, every call fails with exit `11`
and a message that names the disabled API. Then invite the service account in
the Play Console, as the
[service account guide](https://gplay.sh/docs/getting-started/service-account/)
shows.

```bash
# Register the service account JSON. The key goes to the OS keystore.
gplay auth login --service-account ./service_account.json

# Check that the service account can reach your app.
gplay auth doctor --package com.example.myapp

# Pin the package to this repo, so later commands can omit --package.
gplay init --package com.example.myapp
```

Commit `.gplay/config.json`, which `init` writes: CI reads the package from it.
In CI, skip `auth login`. Put the JSON, or the path to its file, in
`GPLAY_SERVICE_ACCOUNT`:

```yaml
- uses: PollyGlot/setup-gplay@v1
- run: gplay releases upload app.aab --track internal
  env:
    GPLAY_SERVICE_ACCOUNT: ${{ secrets.PLAY_SERVICE_ACCOUNT_JSON }}
```

The [CI/CD guide](https://gplay.sh/docs/guides/ci-cd/) has ready-to-paste
jobs. For the full command reference, run `gplay --help` or
`gplay <command> --help`.

## Replacing Fastlane

[Migrating from fastlane supply](https://gplay.sh/docs/migration/fastlane-supply/)
maps every `supply` option to its gplay command and flag. The common jobs look
like this, in a repo where `gplay init` pinned the package:

```bash
# Upload an AAB to the internal track, with localized release notes.
gplay releases upload app.aab --track internal --release-notes-dir ./whatsnew

# Promote it to production at 10%, widen the rollout, then finish it.
gplay releases promote --from internal --to production --staged 0.10 --confirm
gplay releases rollout --track production --staged 0.50 --confirm
gplay releases complete --track production --confirm

# Once: start a metadata tree, like supply's folder, from the live listing.
gplay metadata pull

# After each edit of the tree: review the delta, then publish it.
gplay metadata apply --dry-run
gplay metadata apply --confirm
```

## What it covers

- **Releases:** `releases upload`, `promote`, `rollout`, `halt`, `resume`, and
  `complete`, on standard and closed tracks.
  See [Release flow](https://gplay.sh/docs/guides/release-flow/).
- **Checks before upload:** `releases upload` checks the target API level and
  the 16 KB page alignment of native libraries. `--strict-preflight` turns a
  miss into a failure, and `--mapping` uploads the R8 mapping so Play vitals
  can symbolicate crash stacks.
- **Rollout gated by vitals** (`[experimental]`): `releases gate` advances,
  holds, or halts a staged rollout from its crash and ANR rates.
  See [Vitals-gated rollout](https://gplay.sh/docs/guides/vitals-gated-rollout/).
- **Store listing:** `metadata pull`, `validate`, `apply`, and `images` keep
  titles, descriptions, and images as a tree of files.
  See [Metadata sync](https://gplay.sh/docs/guides/metadata-sync/).
- **Reviews:** `reviews list` and `reviews reply` cover the last 7 days, which
  is all the API returns. `reviews history` (`[experimental]`) reads older
  reviews from the Play Console reports.
  See [Reviews](https://gplay.sh/docs/guides/reviews/).
- **Testers, team, and Data safety:** `testers`, `team`, and `compliance`.
  See [Closed tracks & testers](https://gplay.sh/docs/guides/testers/),
  [Team management](https://gplay.sh/docs/guides/team/), and
  [Data Safety declarations](https://gplay.sh/docs/guides/data-safety/).
- **Vitals:** crash and ANR rates, error reports, and anomalies, read-only.

## Built for agents

An agent needs to know what failed and whether to try again. The exit code
tells it without parsing prose:

| Exit | Meaning | Retry? |
|---|---|---|
| `0` | Success | |
| `2` | CLI misuse: unknown flag, bad value | no |
| `3` | A safety flag such as `--confirm` is missing | re-run with the named flag |
| `4` | Refused by `GPLAY_READONLY` | no |
| `10`, `11` | Authentication failure, or a 403 on the app or the API | no |
| `40`, `50` | Google 5xx, or a network failure | yes |
| `60` | State conflict: open Edit, rate limit, ambiguous target | sometimes |

`gplay exit-codes` prints every code, and
[Exit codes](https://gplay.sh/docs/concepts/exit-codes/) explains each one.
Under `--output json`, a failure also carries a stable `code` and a
`retryable` bit:

```bash
GPLAY_READONLY=1 gplay releases rollout --track beta --staged 0.10 --output json   # refused (exit 4)
```

```json
{
  "error": {
    "code": "POLICY_READONLY",
    "exitCode": 4,
    "retryable": false,
    "message": "refused by GPLAY_READONLY: this command mutates Google Play state and is blocked by the read-only environment policy. ..."
  }
}
```

Four guardrails keep an agent from doing damage:

- `GPLAY_READONLY=1` refuses every command that changes Play state.
- `--dry-run` validates the inputs and previews the change. On `upload`,
  `promote` and `rollout`, `--plan` (`[experimental]`) reads the live track and shows the
  release it targets and the state it ends in.
- A command that reaches real users on `production` needs `--confirm`.
- `gplay schema` (`[experimental]`) describes the API surface offline.

[gplay for AI agents](https://gplay.sh/docs/agents/agent-guide/) covers the
rest.

## Agent skills

A skill turns a natural-language prompt into the matching invocation, safe
defaults included:

> *"Promote the latest internal build of com.example.myapp to beta."*
> → the `gplay-release-flow` skill runs `gplay releases promote --from
> internal --to beta` for you.

Install the current skills:

```bash
npx skills add PollyGlot/google-play-cli-skills
```

Without Node, gplay installs them itself. It needs `git` on your PATH, and
nothing else:

```bash
gplay install-skills
```

`install-skills` fetches the skills with `git` from a commit pinned inside the
binary, never from a branch, so two runs of the same gplay version install the
same reviewed files. Every installed file is verified against that checkout,
unrelated skills in the target directory are left alone, and a failed install
is rolled back to its previous state. They land in `~/.claude/skills` by
default (`--dir` moves them elsewhere). The pin moves with the next gplay
release, so this pack can lag one release behind `npx skills add`.

Skills live in a companion repo,
[**PollyGlot/google-play-cli-skills**](https://github.com/PollyGlot/google-play-cli-skills).
[ADR-0021](docs/adr/0021-companion-skills-repo.md) fixes the roster: one skill
per shipped namespace, plus a `gplay-cli-usage` foundation.
[Agent skills](https://gplay.sh/docs/agents/skills/) lists each one and what it
drives.

## Stability

The Public contract is in force. For every command *not* marked
`[experimental]`, names, flags, semantics, and exit codes will not change
without a major version bump. Newer or less-exercised commands ship
`[experimental]` and stay free to evolve. `--help` is the source of truth: the
label is on the command itself.

<!-- BEGIN GENERATED experimental-commands (make docs-update) -->
Experimental today: `apps audit`, `appstore`, `customapps`, `device-tiers`,
`games`, `iap`, `orders`, `recovery`, `releases artifacts`,
`releases expansion-files`, `releases gate`, `releases generated`,
`releases lifecycle`, `releases sharing`, `releases system-apks`,
`releases version-code`, `reports`, `reviews history`, `schema`, `signing`,
`subscriptions`, `vitals health`, `vitals releases`. Every other command is
frozen, across `apps`, `auth`, `compliance`, `edits`, `exit-codes`, `init`,
`install-skills`, `metadata`, `releases`, `reviews`, `team`, `testers`,
`tracks`, `version`, `vitals`.
<!-- END GENERATED experimental-commands -->

See [Stability and the Public contract](https://gplay.sh/docs/concepts/stability/),
[Migrating to 1.0](https://gplay.sh/docs/guides/migrate-to-1-0/),
[Migrating to 2.0](https://gplay.sh/docs/migration/2.0/), and
the [parking issues](https://github.com/PollyGlot/google-play-cli/issues?q=is%3Aissue+label%3Atype%3Aparking) for what's out of scope.

## Verify a release

<details>
<summary>Confirm an artifact came from this repo's release pipeline (cosign + provenance).</summary>

Every release publishes a cosign signature over `checksums.txt` and a GitHub
build-provenance attestation over each archive. Two independent checks, and
either one confirms the archive came from this repo's release pipeline before
you trust it in CI.

```bash
# 1. Build-provenance attestation (needs the GitHub CLI; no extra download).
#    Proves the archive was built by this repo's release workflow.
gh attestation verify gplay_<version>_<os>_<arch>.tar.gz \
  -R PollyGlot/google-play-cli

# 2. cosign signature over checksums.txt (needs cosign). The checksum file
#    transitively covers every archive it lists, so verify it, then check
#    your archive against it.
cosign verify-blob checksums.txt \
  --bundle checksums.txt.sigstore.json \
  --certificate-identity-regexp '^https://github.com/PollyGlot/google-play-cli/\.github/workflows/release\.yml@' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
shasum -a 256 -c <(grep " gplay_<version>_<os>_<arch>.tar.gz$" checksums.txt)
```

Download `checksums.txt` and `checksums.txt.sigstore.json` from the same
[release](https://github.com/PollyGlot/google-play-cli/releases) as the
archive. The install script already checks the SHA-256 against `checksums.txt`
and [fails closed](#install); these commands add provenance and signature
verification on top.

</details>

## Commercial support

gplay is free and stays MIT. If your team wants hands-on help adopting it
(wiring it into CI, migrating from Fastlane supply, a custom release
workflow), the maintainer takes freelance work: [get in touch](https://pavlotrinko.com/en/contact/).

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). TL;DR: open an issue first for
anything bigger than a typo, branch from `main`, open a PR.

Every decision lands in a document before it lands in code, so contributors
and agents start from the same page:

- [**AGENTS.md**](AGENTS.md): working instructions for coding agents
  (conventions, build and test, the PR gate).
- [**GLOSSARY.md**](GLOSSARY.md): canonical terms (Edit, Account, Project,
  ...). Use them verbatim.
- [**docs/DESIGN.md**](docs/DESIGN.md): CLI conventions across commands
  (auth precedence, exit codes, output format, verbosity, edit lifecycle).
- [**docs/CI_CD.md**](docs/CI_CD.md): how to wire `gplay` into a CI pipeline
  (credentials, exit codes, release verification).
- [**docs/adr/**](docs/adr/): Architecture Decision Records.

## License

[MIT](LICENSE). © 2026 Pavlo Trinko.

## Not affiliated with Google

`gplay` is an independent open-source project. It calls the public Google
Play Developer API. Google LLC does not endorse, sponsor, or maintain it. "Google Play" is a trademark of Google LLC.
