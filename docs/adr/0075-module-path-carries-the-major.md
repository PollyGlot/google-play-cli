# ADR-0075: The Go module path carries the major version, and moves inside the release PR

## Status

accepted (2026-12-22), completes [ADR-0010](./0010-versioning-public-contract-and-ga.md)
(amendment of 2026-12-22, item 3) and [ADR-0008](./0008-release-pipeline.md)

## Context

From v2 on, Go requires the major version at the end of the module path, and
ignores a tag that does not match. gplay 2.0.0 shipped without `/v2` in
`go.mod`, so `go install github.com/PollyGlot/google-play-cli/cmd/gplay@latest`
kept installing v1.7.1 for every 2.x release, without an error
([#1033](https://github.com/PollyGlot/google-play-cli/issues/1033)). No build,
test or release step looked at it: archives, image and cask do not use the
module path.

## Decision

- **The module is `github.com/PollyGlot/google-play-cli/v2`.** GitHub URLs, the
  container image and the tap keep their names: only Go package paths take the
  suffix. The binary stays the only supported consumer: the packages are not a
  Go API.
- **`go.mod` and `.release-please-manifest.json` always agree on the major.** A
  test compares them, offline, and runs in a required check on every PR, the
  release PR included.
- **So the next major moves the path inside its release PR.** The test refuses
  the move earlier, while the manifest is still at 2.x, and refuses a release PR
  at 3.0.0 without it. That is wanted: the tag which first needs `/v3` is the one
  that carries it, and no 2.x release can be cut from a `/v3` tree. Push the move
  to the release PR branch as its last commit, since release-please rewrites
  that branch each time `main` moves:

  ```bash
  go mod edit -module github.com/PollyGlot/google-play-cli/v3
  git grep -lE 'google-play-cli/v2/(cmd|commands|internal)' -- ':!docs/adr' ':!CHANGELOG.md' ':!website/src/content/docs/docs/migration' |
    xargs perl -pi -e 's#(google-play-cli)/v2/(cmd|commands|internal)\b#$1/v3/$2#g'
  ```

- **After each release, a job installs the new tag with `go install`** and fails
  when `gplay version` prints another version. It runs after publication because
  the Go proxy only serves a public tag, and it can undo nothing.

## Consequences

- `go install` without `/v2` stays on v1.7.1. Go offers no redirect from one
  major to the next, and tags are immutable on the proxy: 2.0.0 to 2.9.0 can
  never be installed that way.
- A build from a checkout now reports a v2 pseudo-version, no longer a v1 one.
- Each major costs one mechanical commit over every Go file, at a moment when no
  other PR is open.
