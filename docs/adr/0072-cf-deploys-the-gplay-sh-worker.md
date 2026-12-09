# ADR-0072: `cf` deploys the gplay.sh Worker, wrangler only bundles it

## Status

accepted (2026-12-09)

Amends the deploy tooling of [ADR-0009](./0009-install-distribution-vanity-domain.md)
and [ADR-0025](./0025-website-served-from-install-worker.md): where they say
`wrangler deploy`, read `cf build` then `cf deploy --prebuilt`. Their token
scope, account-ID handling and manual domain binding are unchanged.

## Context

Cloudflare's CLI `cf` reached 1.0.0 on 2026-12-08 and replaces wrangler for
building and deploying Workers. The `gplay-site` Worker was described in
`deploy/gplay.sh/wrangler.toml` and deployed by `cloudflare/wrangler-action`,
which installed whatever wrangler release it defaulted to.

## Decision

- **The Worker is described in `deploy/gplay.sh/cloudflare.config.ts`**,
  written by `cf migrate` from the former `wrangler.toml`: same name,
  compatibility date, `workersDev: false`, observability, asset handling and
  `ASSETS` binding. No account ID and no routes: the account comes from the
  `CLOUDFLARE_ACCOUNT_ID` variable, and the custom domains stay bound by hand.
- **`deploy/gplay.sh/package.json` owns the Worker** and pins `cf` and
  `wrangler` exactly, with a committed lockfile. CI runs the project's copy
  through `npx`, never a version an action picks.
- **Wrangler stays as the bundler.** Without `@cloudflare/vite-plugin`,
  `cf build` delegates bundling to wrangler, configured by
  `wrangler.config.ts` (the asset directory, `../../website/dist`). The Worker
  is one plain `worker.js` with no build of its own, so adopting Vite to drop
  wrangler would add a toolchain for nothing.
- **Build once, deploy the build.** `deploy-site.yml` runs `cf build` without
  the token, then `cf deploy --prebuilt` with `CLOUDFLARE_API_TOKEN` and
  `CLOUDFLARE_ACCOUNT_ID` in that step only. `site.yml` runs `cf build` and
  `cf deploy --prebuilt --dry-run` on pull requests touching `deploy/**`, so a
  broken config shows up on the pull request. `site.yml` is not a required
  check, so `scripts/merge-pr.sh` does not wait for it.
- **`cf` 1.0.0 is pinned the day after its release**, against the week of
  cooldown the npm dependencies of the deploy job otherwise get. The migration
  is the reason; Dependabot applies the cooldown to every later bump.

## Consequences

- `cf migrate` proved equivalent: from the same `website/dist`,
  `wrangler deploy --dry-run` on the old config and `cf build` produce a
  byte-identical `worker.js` and the same 679 asset files, and
  `cf deploy --prebuilt --dry-run` reports the same single `ASSETS` binding.
- Two npm installs in the deploy job: the site's runs its install scripts as
  before, the Cloudflare CLI's runs with `--ignore-scripts`.
- Dropping wrangler entirely is a separate change: it needs `cf` to bundle a
  plain Worker on its own, or the Vite plugin.
