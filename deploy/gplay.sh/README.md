# gplay.sh — site + install-script Cloudflare Worker

A single Cloudflare Worker (`gplay-site`) that serves the gplay **website** and
the **install script** from one deployable:

```bash
curl -fsSL https://gplay.sh/install | sh
```

The website ([`website/`](../../website/)) is built to `website/dist` and
uploaded as Worker **static assets**; the `/install` endpoint is dynamic:
[`worker.js`](worker.js) resolves the latest release tag and proxies
[`install.sh`](../../install.sh) as of that tag, as `text/plain`. The repo stays
the single source of truth with no static copy to drift, and an installer change
reaches users only through a release, never straight from `main`. Rationale:
[ADR-0009](../../docs/adr/0009-install-distribution-vanity-domain.md) (install
endpoint) and
[ADR-0025](../../docs/adr/0025-website-served-from-install-worker.md) (serving
the site from the same Worker).

## Routes

| Request | Behaviour |
| --- | --- |
| `GET`/`HEAD` `/install` (or `/install.sh`) | proxies `install.sh` at the latest release tag, `text/plain`, 5 min cache, tag in `x-gplay-installer-ref`; `503` if no tag resolves (see below) |
| `docs.gplay.sh/<path>` | 301 → `https://gplay.sh/docs/<path>` |
| `www.gplay.sh/<path>` | 301 → `https://gplay.sh/<path>` |
| `GET` any page with `Accept: text/markdown` | the page's Markdown twin (docs `*.md`, or `llms.txt` for `/`), `text/markdown` |
| anything else | the static Astro site (landing + docs), with its own 404 page |

Every HTML document also carries an agent-discovery `Link` header (RFC 8288)
pointing at the docs, `llms.txt`, and the Agent Skills Discovery index served at
`/.well-known/agent-skills/index.json`. The discovery surfaces — and the ones
deliberately **not** published (OAuth/OIDC, MCP, RFC 9727 API catalog) — are
reasoned through in
[ADR-0029](../../docs/adr/0029-agent-discovery-surface.md).

`runWorkerFirst: true` in [`cloudflare.config.ts`](cloudflare.config.ts) is what
lets the handler intercept `/install`, the docs/www hostnames, and Markdown negotiation
before falling through to asset serving.

### Which installer `/install` serves

The tag comes from the GitHub REST API (`releases/latest`), cached at the edge
for 5 minutes, so a new release reaches `/install` within minutes. If the API
fails (the unauthenticated rate limit is shared by every Worker egress IP), the
Worker reads the tag from the `github.com/<repo>/releases/latest` redirect
instead and logs an `install_ref_fallback` event. If neither yields a tag it
answers `503` and logs `install_unresolved`: it never falls back to `main`.
Failed lookups are not cached. An `install.sh` change on `main` therefore reaches
users at the next release, not before.

Tests: [`install.test.mjs`](install.test.mjs) (`node --test`, offline, a fake
`fetch` stands in for GitHub).

```bash
curl -sI https://gplay.sh/install | grep -i x-gplay-installer-ref   # which tag is live
```

## Tests

[`worker.test.mjs`](worker.test.mjs) drives the Worker's `fetch` entry point
with a fake `env.ASSETS` binding and a stubbed upstream `fetch`: hostname
redirects (the `/docs2` lookalike included), the `/install` route's headers,
logging and 405 branch, `Accept` q-value negotiation, Markdown twin lookup with
304 passthrough, and the `Link`/`Vary`/security headers. The `/install` tag
resolution and its fail-closed answers live in
[`install.test.mjs`](install.test.mjs). No network, no Cloudflare CLI:

```bash
make worker-test   # node --test on both files
```

The "Docs sanity" required check runs both on every PR, and
`.github/workflows/site.yml` runs them on pull requests touching `deploy/**`.

## Deploy

**The Worker deploys automatically.** Any push to `main` that touches
`website/**` or `deploy/gplay.sh/**`, every published release (to refresh the
generated CLI reference), and *workflow dispatch* trigger
[`.github/workflows/deploy-site.yml`](../../.github/workflows/deploy-site.yml),
which builds the gplay binary, builds the site, then runs `cf build` and
`cf deploy --prebuilt` from this directory. `cf` and the wrangler it delegates
the bundling to are pinned in [`package.json`](package.json)
([ADR-0072](../../docs/adr/0072-cf-deploys-the-gplay-sh-worker.md)). On pull
requests, `site.yml` runs the same build and `cf deploy --prebuilt --dry-run`.

This needs one repo secret, `CLOUDFLARE_API_TOKEN`, and one repo variable,
`CLOUDFLARE_ACCOUNT_ID`:

1. Cloudflare dashboard → **My Profile → API Tokens → Create Token**, custom
   token with **only** `Account → Workers Scripts → Edit`, scoped to the one
   account that owns this Worker. Suggested name: `gplay-site-deploy (GitHub
   Actions)`. (Workers Scripts:Edit covers the static-assets upload.)
2. Repo → **Settings → Secrets and variables → Actions → New repository
   secret**, name `CLOUDFLARE_API_TOKEN`. Add the account ID as a repository
   **variable** named `CLOUDFLARE_ACCOUNT_ID` (it is config, not a credential).

The token stays minimal on purpose (public repo): it can republish the Worker
and its assets and nothing else. The one-time custom-domain binding below needs
broader zone permissions and is therefore done **manually**, never from CI.

### Manual deploy (first-time domain binding / dispatch / debugging)

The assets must exist before `cf build`, so build the site first:

```bash
# from the repo root
make build                       # produces bin/gplay for the CLI reference
cd website && npm ci && npm run build && cd -
```

Install the pinned Cloudflare CLI in this directory, so every `npx cf` below,
the login included, runs the version from `package-lock.json`:

```bash
cd deploy/gplay.sh
npm ci
```

Authenticate to Cloudflare once, either an interactive login (nothing to
store) or a scoped token in the environment:

```bash
npx cf auth login
# or
export CLOUDFLARE_API_TOKEN=…
export CLOUDFLARE_ACCOUNT_ID=…   # needed if the token can't auto-discover it
```

The account ID stays out of `cloudflare.config.ts` (a public file): CI reads it
from the `CLOUDFLARE_ACCOUNT_ID` repository variable. Then build and deploy:

```bash
npx cf build
npx cf deploy --prebuilt --dry-run   # bindings and upload size, no upload
npx cf deploy --prebuilt
```

Logs: observability is on, so `npx cf observability tail --worker gplay-site`
streams live invocations after `cf auth login` (the CI token lacks the scope), and Workers Logs keeps them queryable in the dashboard.

`workersDev: false`, so the Worker has **no public `*.workers.dev` URL** — it
is reachable only through its custom domains. To smoke-test before binding DNS,
temporarily set `workersDev: true` (or toggle the Worker URL on in the
dashboard → Domains), test, then turn it back off:

```bash
curl -fsSL https://gplay-site.<subdomain>.workers.dev/install | sh
open  https://gplay-site.<subdomain>.workers.dev/
```

## Attaching the gplay.sh domains (one-time, manual)

Done in the dashboard because it needs zone DNS/Routes edit — permissions the CI
token deliberately lacks (ADR-0009). Prerequisite: the `gplay.sh` zone is added
to this Cloudflare account and the registrar's nameservers point at Cloudflare
(Porkbun → Cloudflare, already done).

1. **Workers & Pages → `gplay-site` → Settings → Domains & Routes → Add → Custom
   domain.** Add each of:
   - `gplay.sh` (apex)
   - `www.gplay.sh` (optional; the Worker 301s it to the apex)
   - `docs.gplay.sh` (the Worker 301s it to `gplay.sh/docs`)

   Cloudflare creates the proxied DNS records and issues TLS certificates
   automatically — no manual `A`/`CNAME` entries needed for custom domains.

2. Verify end-to-end:

   ```bash
   curl -fsSL https://gplay.sh/install | sh           # installer
   curl -sI   https://docs.gplay.sh/ | grep -i location  # → https://gplay.sh/docs
   curl -sI   https://www.gplay.sh/  | grep -i location  # → https://gplay.sh/
   open       https://gplay.sh/                        # landing
   open       https://gplay.sh/docs/                   # docs
   ```

3. Only **after** `https://gplay.sh/install` is verified live, flip the
   remaining published references in a separate PR, per ADR-0009 — the repo
   `README.md`, `.goreleaser.yaml` `release.header`, and the `install.sh` header
   comment still point at the raw GitHub URL as the working fallback.

The raw GitHub URL keeps working throughout, so nothing breaks if a binding step
is delayed.
