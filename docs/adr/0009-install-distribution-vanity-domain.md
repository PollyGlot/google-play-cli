# Serve the install script from a vanity domain via a Cloudflare Worker proxy

The `curl … | sh` entry point is served at `https://gplay.sh/install` by a
Cloudflare Worker that proxies [`install.sh`](../../install.sh) as of the latest
release tag, as `text/plain` (from `main` until the
[2026-09-26 amendment](#amendment-2026-09-26-601-serve-the-latest-release-tag-not-main)).
The Worker, its config, and deploy notes live in
[`deploy/gplay.sh/`](../../deploy/gplay.sh/).

Status: accepted (the install-proxy decision below stands, its source amended);
**extended — not superseded — by [ADR-0025](./0025-website-served-from-install-worker.md)**,
which puts the website on this same Worker (see the update note below).
**Amended (2026-09-26, #601):** point 3 ("`main`, not a tag") is reversed; the
Worker now serves `install.sh` from the latest release tag (see the amendment at
the end).

amended (2026-11-20): implementation decisions moved from code comments

**Update — [ADR-0025](./0025-website-served-from-install-worker.md):** the
`gplay.sh` domain is now registered and on Cloudflare, and the full website
(issue #86, listed as out of scope below) is served from **this same Worker**
via static assets. The deploy automation described under "When and how the
Worker is deployed" was consolidated into `deploy-site.yml` accordingly. The
repository root `README.md`, `.goreleaser.yaml`, and `install.sh` header now
point at `https://gplay.sh/install` (flipped once the domain went live — issue
#85). The Worker proxies `install.sh` from the raw GitHub URL at the latest
release tag (see the 2026-09-26 amendment); that raw URL at a tag stays a
working fallback. *(Corrected 2026-11-20: this note said `main`, which the
amendment had already reversed.)*

## Why

1. **A short, trustworthy install URL.** `curl -fsSL https://gplay.sh/install | sh`
   reads as a real product; the raw `raw.githubusercontent.com/PollyGlot/…/main/install.sh`
   does not.

2. **Worker proxy, not a static copy.** The Worker fetches `install.sh` from
   `main` on each request (with a short cache). The repo stays the single source
   of truth — there is no second copy to forget to redeploy. This is the main
   reason to prefer a Worker over hosting the script as a static asset.

3. **`main`, not a tag.** *(Reversed by the 2026-09-26 amendment below.)*
   `install.sh` resolves the latest release itself via the GitHub API, so
   proxying `main` means the endpoint always serves the newest installer
   without any per-release deploy step.

4. **HTTPS is non-negotiable for `curl | sh`.** Serving from a domain we control,
   over TLS, on Cloudflare's edge, is the baseline security posture for a piped
   shell installer.

## What we lose

- **A recurring cost and a renewal to remember.** `.sh` is a premium TLD
  (~$31 first year, ~$47/year after). Letting it lapse would break every
  published install command, so it becomes a standing operational commitment for
  as long as the project ships.
- **An extra hop in the install path.** Cloudflare sits between the user and
  GitHub. If the Worker is misconfigured or Cloudflare has an incident, installs
  fail even when GitHub is healthy. Mitigated by keeping the raw GitHub URL as a
  documented fallback.

## Considered options

- **Raw GitHub URL (status quo).** Free, zero maintenance, already live — but
  long, ugly, and visibly GitHub-bound. Kept as the fallback and as the value
  the published references use until `gplay.sh` is live.
- **302 redirect to raw GitHub** (a Cloudflare redirect rule, no Worker).
  Simplest, and `curl -fsSL` follows redirects (`-L`). Rejected as the primary
  mechanism: it leaks the GitHub URL, can't pin a version or add headers, and
  depends on redirect-following. The Worker is barely more code and strictly
  more controllable.
- **Static copy of the script** deployed alongside a Worker/Pages site.
  Rejected: reintroduces drift between the served script and `install.sh` in
  the repo.
- **A full landing site at `gplay.sh`** (docs, wall of apps).
  Out of scope *for this ADR* — a much larger, orthogonal effort tracked as
  issue #86. Now decided in
  [ADR-0025](./0025-website-served-from-install-worker.md): the site rides on
  this same Worker as static assets.

## When and how the Worker is deployed

The Worker is **Deployed** (`wrangler deploy`) only when its own code changes
(`deploy/gplay.sh/**`) — never on a CLI **Release** and never when `install.sh`
changes. This decoupling is the whole point of the proxy: `install.sh` is fetched
live from `main` (since the 2026-09-26 amendment: from the latest release tag,
resolved per request), and the installer resolves the latest release itself, so
neither a script edit nor a new CLI version requires touching the Worker. The only changes
that warrant a Deploy are edits to `worker.js` / `wrangler.toml` (e.g. attaching the
`gplay.sh` custom domain, adjusting cache or routes) — expected to happen a handful
of times in the project's life.

Deployment was originally automated via `deploy-worker.yml`, gated on
`push: main` **path-filtered to `deploy/gplay.sh/**`**. The trigger is the *path*,
not the *kind of merge*: the workflow stayed dormant on the vast majority of PRs and
fired only on the rare Worker-code change. (Since [ADR-0025](./0025-website-served-from-install-worker.md)
this is `deploy-site.yml`, which additionally fires on `website/**` because the
Worker now carries the site assets too; the release commit touches `website/`, so
each release redeploys it.)

### Why automate something that runs twice a year

Not to save time — there is none to save on two events. The value is eliminating
**silent drift**: a Worker-code change (typically uncommenting the `routes` block to
bind `gplay.sh`) that is merged but never `wrangler deploy`-ed leaves git and
production disagreeing with no error surfaced. That is precisely the failure mode
this ADR's "single source of truth" stance exists to prevent for the script — so we
prevent it for the Worker code too.

### Token scope on a public repo

The deploy secret (`CLOUDFLARE_API_TOKEN`) is deliberately **minimal**: account-level
`Workers Scripts:Edit`, nothing more. On a public OSS repo a leaked secret is a
high-value target, so the token can at worst republish the Worker script — it cannot
edit DNS or create routes. The one-time binding of the `gplay.sh` custom domain
(which *does* need `DNS:Edit` + `Workers Routes:Edit` on the zone) is done **manually**
with a local `wrangler deploy`, so those broader permissions never live in repo
secrets. DNS stays out of CI permanently; only Worker-code publishing is automated.

Keeping the token that minimal has one consequence: `wrangler deploy` cannot
auto-discover the account (that lookup hits `/memberships`, which needs
`Memberships:Read` — i.e. User → Memberships → Read), so it would fail with
`Authentication error [code: 10000]`. (Wrangler's own error text points at
`User Details:Read`, but that scope only governs the email shown by `whoami`;
the account lookup itself is gated by `Memberships:Read`.)
The fix is to pass the account ID **explicitly** rather than broaden the token —
via the `accountId` input of `cloudflare/wrangler-action`, sourced from the GitHub
Actions variable `vars.CLOUDFLARE_ACCOUNT_ID`.

The account ID is **config, not a credential** — it grants nothing on its own and
appears in dashboard URLs — so committing it to `wrangler.toml` would be harmless.
We still keep it out of this public file, as a GitHub Actions *variable* (not a
secret: a variable is the honest classification for non-sensitive config). This
mirrors the reference project `RhysSullivan/executor`, which likewise never commits
its account ID and sources it from CI configuration. The net effect: nothing in
the repo identifies the Cloudflare account, and the deploy token remains
`Workers Scripts:Edit` only.

The `push: main` trigger is also what keeps the secret safe from fork PRs: it runs
only on already-merged (maintainer-reviewed) code, never on untrusted `pull_request`
events, so the token is never exposed to a contributor's fork.

## Note on tooling

The Cloudflare MCP server connected to this project is **read-only for Workers**
(`workers_list`, `workers_get_worker`, `workers_get_worker_code`) and exposes no
DNS tools. Deployment is therefore done with Wrangler locally
(`wrangler login` + `wrangler deploy`), not via MCP. See
[`deploy/gplay.sh/README.md`](../../deploy/gplay.sh/README.md).

## Amendment (2026-09-26, #601): serve the latest release tag, not `main`

Point 3 traded safety for convenience, and the trade no longer holds. Proxying
`main` meant any commit landing there reached every `curl -fsSL
https://gplay.sh/install | sh` within the 5-minute edge cache: no release, no
tag, no checksums. The binary that script downloads needs release-please, a
tag, a cosign-signed checksum file; the script that verifies it needed none of
that. `main` also has a non-human writer: the gplay-cli GitHub App in the ruleset
bypass, which the Discovery watch uses to auto-merge. A leaked App key or a
bot-merged change to `install.sh` would have been code execution on every
installer user's machine, CI runners included (audit finding SEC-05).

Decision: the Worker serves `install.sh` from the **latest release tag**.

- **Resolution.** The tag comes from the GitHub REST API
  (`repos/PollyGlot/google-play-cli/releases/latest`, which skips drafts and
  prereleases), edge-cached for 5 minutes so a release reaches `/install` within
  minutes, with no Worker deploy per release: the decoupling of "When and how the
  Worker is deployed" below still holds.
- **Fallback, explicit and still a tag.** Unauthenticated API calls are rate
  limited per IP and Worker egress IPs are shared, so a failed API lookup falls
  back to the `github.com/<repo>/releases/latest` redirect, which names the same
  tag without the API. That path logs `install_ref_fallback`. If neither yields
  a release-shaped tag the Worker answers `503` and logs `install_unresolved`:
  it never serves `main`, silently or otherwise. Failed lookups are not cached,
  so the next request retries.
- **Visible.** The response carries `x-gplay-installer-ref: <tag>`.
- **Tested offline.** `deploy/gplay.sh/worker.test.mjs` (`node --test`, a fake
  `fetch`) runs in the "Docs sanity" required check and in `make check`.

What we lose: an `install.sh` fix on `main` reaches users only at the next
release. That is the point: installer changes now ship through the same
reviewed release path as the binary. An urgent installer fix is an urgent
release.

Considered: uploading `install.sh` as a release asset and redirecting to
`releases/latest/download/install.sh`. Rejected for now: it needs a GoReleaser
change and a release before the Worker can switch, and a raw file at the tag is
already immutable enough for this threat model. Restricting the Discovery
auto-merge to its declared paths was also weighed and dropped as the primary
fix: it narrows one writer, not the class of problem.

## Implementation notes

### Tag resolution in the Worker

- **Only a release-please shaped tag is accepted** (`vX.Y.Z`, with an optional
  prerelease suffix). The tag is spliced into the raw URL the Worker fetches,
  so anything else returned by either lookup is treated as a failed lookup.
- **The lookup never throws.** The Worker's top-level handler degrades to
  plain asset serving when routing throws (ADR-0069), which would turn a
  lookup error into a 404 page. The resolver returns a null tag with the
  errors it met instead, and the `/install` route answers the fail-closed
  `503` itself.

### Checksum verification in `install.sh`

- **Verification is fail-closed.** A missing `checksums.txt`, a
  `checksums.txt` without exactly one entry for the archive, a missing digest
  tool, or a mismatch all abort the install. A "warn and continue" on a
  missing checksum would let anyone who can influence the download path
  withhold it and get a silent unverified install (downgrade by omission).
  `GPLAY_INSTALL_NO_VERIFY=1` is the single, greppable bypass, for trusted
  mirrors and air-gapped installs.
- **The archive name is matched as an exact field, never as a regex over the
  line.** The name contains dots, so a loose pattern would let a hostile
  `checksums.txt` satisfy the lookup with an entry for another artifact.
  GoReleaser writes `<sha256>  <name>`, and a leading `*` on the name marks
  binary mode, so both spellings match.

### Install telemetry

- **Each `/install` hit is logged as one structured object** (`install_hit`:
  method, path, user agent, referer, country, AS organisation). Workers Logs
  indexes object fields, so hits group by client (curl, CI, browser) and by
  network owner (GitHub-hosted runners show under their cloud provider).
- **No IP is logged.** AS organisation and country attribute the traffic
  without storing anything personal.
- **Release download counts measure installs, not script fetches.**
  `install.sh`, the Homebrew cask and a manual download all pull the same
  release archive, so `scripts/stats.sh` reads the per-asset
  `download_count` of the GitHub Releases API as the sum of all three. Script
  fetches from `gplay.sh/install` are only in the Worker logs. GitHub does not
  de-duplicate bots or mirrors: a release whose every platform archive shows
  the same nonzero count is flagged as a likely crawler and left out of the
  human estimate.
