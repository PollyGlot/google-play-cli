# Store image reconciliation: content-hash identity, `missing == empty`, explicit-only full clear

## Status

accepted

amended (2026-11-20): implementation decisions moved from code comments; decision 4 names the bypass flag by its 2.0.0 name

amended (2026-12-22): without `--prune`, a gallery left out of order next to online-only images is reported `outOfOrder` instead of `unchanged` ([#1050](https://github.com/PollyGlot/google-play-cli/issues/1050))

## Context

`gplay metadata images` extends the Store front (per-locale) surface from
text Listings (`edits.listings`, ADR-0011) to store images
(`edits.images`): the singular slots `icon`, `featureGraphic`,
`tvBanner` and the gallery slots `phoneScreenshots`,
`sevenInchScreenshots`, `tenInchScreenshots`, `tvScreenshots`,
`wearScreenshots`. (The decision first listed a fourth singular slot,
`promoGraphic`. Google later removed it from the `AppImageType` enum and
Play answers a request on it with a 400, so gplay dropped it; see the
last consequence below.) It reuses ADR-0011's stance — additive by default,
`--prune` to delete, one atomic Edit, online `--dry-run`, `--confirm`
gate — but **cannot** reuse its reconciliation mechanics, and that
divergence is surprising enough to record.

Two properties of `edits.images` break the text model:

1. **No caller-assigned key.** A Listing field is keyed by name
   (`title`, `fullDescription`) and the value *is* the content, so
   `listings.patch` upserts by field. An image has no such key: the API
   assigns each image a server-side `id` and a content `sha256`, and
   `images.upload` cannot name a slot position. There is nothing to
   `patch` — only "what is the set of images in this slot, by content".

2. **A slot is a set, represented on disk by a directory.** The text
   "missing ≠ empty" rule (ADR-0011 §2) relies on a *0-byte file* being
   a first-class git artifact: it commits, diffs, and round-trips. The
   image analog of "empty" is an *empty directory* — and **git does not
   track empty directories**. An "empty directory = delete every image
   in this slot" signal therefore cannot survive a `clone`/`checkout`,
   is never emitted by `pull` (which, like its text sibling, only writes
   slots that have content online), and would only ever exist as a
   hand-authored form in the exact shape git destroys — while a *stray*
   empty directory (left by an `rm`, a tool artifact) would silently
   trigger a destructive `deleteall`.

## Decision

1. **Content-hash identity, order-aware for galleries.** The unit of
   reconciliation is the **Image slot**: one `(locale, image type)`
   pair. The `edits.images` API carries no order field — display order
   is upload order — so a gallery slot is reconciled as an **ordered
   sequence**, not a set: the on-disk filename sort is the display order
   (the `fastlane supply` convention). `apply` compares the local
   sequence (files sorted by name, by `sha256`) against the live
   sequence (the API returns `sha256` per image in `images.list`). For a
   singular slot, or a gallery whose content and order already match,
   identical → no-op. A gallery that differs in **content or order** is
   reconciled by `deleteall` + re-upload in order (the only way to
   reorder, since there is no position patch); this stays one commit per
   `apply` and galleries are small (≤8). Under `--prune`, online images
   absent from the local sequence are removed; without it, the additive
   default never deletes. Reordering a gallery that also holds online-only
   images would delete them, so without `--prune` its order is left as it
   is and the slot is reported `outOfOrder`, with a `reason` naming
   `--prune`.

2. **`missing == empty` — both mean "unmanaged".** A slot whose
   directory is **absent or empty** (or, for a singular type, whose file
   is absent) is **not managed**: its live slot on Play is left entirely
   untouched, never pruned. This deliberately **inverts** the text rule
   ("missing ≠ empty"): for images, an empty/absent directory and a
   stray empty directory must be indistinguishable and harmless, because
   git cannot tell them apart and cannot preserve the difference anyway.

3. **Full-slot deletion is explicit, never by omission.** Because
   `missing == empty`, there is no on-disk way to drive a slot to zero
   images. That is intentional: emptying a slot (e.g. unpublishing every
   screenshot of a locale) is rare and destructive and must not be
   expressible "by accident of tree shape". A dedicated, `--confirm`-d
   clear gesture (`metadata images clear`, parked as [#521](https://github.com/PollyGlot/google-play-cli/issues/521)) is the
   only path to zero; `apply --prune` can shrink a managed gallery but
   never empties it.

4. **Exhaustive offline validation, but Play stays the ultimate
   authority.** The `edits.images` API exposes **no** endpoint that
   returns the asset rules — dimensions, ratios, byte sizes, counts live
   only in Google's published docs and are enforced only at
   upload/commit. `metadata images validate` therefore encodes those
   rules as a **versioned, datestamped table in code** (single source,
   citing the doc URL) and checks them all offline: exact dimensions
   (`icon` 512×512, `featureGraphic` 1024×500, `tvBanner` 1280×720),
   screenshot range + ratio, format (png/jpg/jpeg), per-image byte size,
   and per-slot count (1–8). Dimensions/format are read via the stdlib
   `image.DecodeConfig` (header only, no pixel decode, no external dep —
   consistent with ADR-0007). This is deliberately strict (the intent is
   "respect the guidelines to the pixel"), and `apply` runs it as a
   fail-fast pre-check.

   The hard limit on this strictness: because the rule table is
   hand-maintained and Google can change a limit, gplay must never be
   *permanently* more restrictive than Play. `apply --skip-preflight`
   (named `--no-validate` until 2.0.0,
   [ADR-0048](./0048-v2-release-train.md)) bypasses the offline check and lets the upload/commit be the judge,
   so a stale table can never block in CI an upload Play would accept.
   Likewise the required-slot rule (Play needs an icon, a feature
   graphic, and a minimum screenshot count to publish) is not specially
   cased: a single atomic Edit (ADR-0011 §5) means a `--prune` that
   drops a slot below Play's minimum is **rejected at commit** and the
   Edit auto-discards, store untouched. Offline `validate` is a friendly
   early failure and the *default* gate; Play's commit is the authority.

5. **A dedicated image diff schema — parallel sibling, not a shared
   envelope.** ADR-0011 §6 anticipated that image scope would "add
   records without reshaping" to the text dry-run schema. The separate
   sub-namespace decided here (Decision §2, and the Q2 command split)
   changes that premise: because `metadata apply` (text) and
   `metadata images apply` are distinct commands, a single `--dry-run`
   document is **always either text or images, never both** — so a
   shared envelope would only produce a union type with half its fields
   always null. `metadata images apply --dry-run --output json` instead
   emits its **own** schema that keeps the text schema's *shape and
   conventions* (a flat outer object, a flat counter `summary` so a CI
   gate stays one `jq` line) but uses image-native fields:

   ```json
   {"package": "...",
    "slots": [{"locale", "imageType", "op", "sha256", "position", "reason"}],
    "summary": {"upload": N, "delete": N, "reorder": N, "unchanged": N, "outOfOrder": N}}
   ```

   where `op ∈ {upload, delete, reorder, unchanged, outOfOrder,
   untouchedSlot}`. `reason` accompanies `outOfOrder` only, and
   `summary.outOfOrder`, absent when zero, is not a change: nothing is
   written for it. A
   reordered gallery emits one `reorder` record for the slot (not one
   per image), plus `upload`/`delete` records for genuine adds/removes,
   so `summary` stays honest. This **deliberately supersedes** ADR-0011
   §6's "shared, no reshaping" anticipation; the two schemas are a
   learnable family, not one envelope. Like the text schema it is an
   ADR-0003 exception and falls under the Public contract once GA.

## Consequences

- The text and image surfaces share ADR-0011's *stance* (additive,
  `--prune`, atomic Edit, online dry-run, `--confirm`) but differ on the
  on-disk contract: text is "missing ≠ empty", images are
  "missing == empty". `metadata images` is a separate sub-namespace, not
  a fold into `metadata apply`, precisely so these two reconciliation
  rules never collide under one command.
- `pull` then `apply` with no edits stays a guaranteed no-op: `pull`
  writes a slot directory only for a slot that has images online, so it
  never emits the empty form, and content-hash identity makes a
  re-`apply` of identical bytes upload nothing. Since `images.list`
  returns no original filename, `pull` downloads each image's bytes
  (from the API `url`) and **synthesizes** names: singular slots as
  `<type>.<ext>`, gallery slots as `1.<ext>`…`N.<ext>` in display order
  (filename sort = order, the Q4 rule; Play's 8-image cap means no
  two-digit sort hazard, so no zero-padding). The extension is derived
  by sniffing the image bytes (PNG/JPEG magic number), not the response
  `Content-Type`. App name and per-locale title are deliberately **not**
  in filenames — the tree root already scopes one package and the path
  already carries locale + type + order (the `fastlane` convention).
- Driving a slot to zero images is not possible in this PRD's scope;
  attempting it (an empty/absent directory) is a silent no-op by design.
  The `metadata images clear` escape hatch is parked as [#521](https://github.com/PollyGlot/google-play-cli/issues/521).
- The on-disk layout and the `missing == empty` semantics fall under the
  Public contract (ADR-0010) once GA: stable, changeable only with a
  major bump.
- **Soundness assumption (must be verified, has a fallback).** The
  content-hash model is only correct if Play stores image bytes verbatim
  — i.e. `sha256(local file) == sha256` returned by `images.list` for
  that image. If Play transcoded/recompressed store images, the remote
  hash would never match and every `apply` would re-upload every image
  forever. The first implementation slice **must** include an
  integration test (upload → `list` → assert remote `sha256` equals the
  local file's) before the fine-grained diff is relied on. If the
  assumption fails, the designed fallback is **always-replace galleries**
  (`apply` does `deleteall` + re-upload the managed local sequence rather
  than diffing) — correct but less economical. The fallback is
  preferred over a local `sha256 → image id` manifest, which would add a
  hidden third source of truth and contradict "disk and Play are the
  only two authorities".
- **The slot set follows the API enum, checked offline.** The type table
  in `internal/play/images` is hand-written, so it once kept
  `promoGraphic` after Google dropped it from `AppImageType`, and every
  `images list`, `pull` and `apply` without `--type` failed on Play's 400.
  A test now compares the table with the `imageType` enum of the
  `edits.images` methods in the embedded Discovery snapshot, so the weekly
  refresh fails instead. A removed slot stays known as *retired*: a file
  named after it (a fastlane supply `images/promoGraphic.png`) is never
  read as a slot, and `apply` and `validate` print a `warning:` naming it
  rather than skipping it without a word, because the operator would
  otherwise believe it is managed.
- **Pull must download the stored file, and proves it did.** The
  soundness check above covers what `apply` uploads, not what `pull`
  downloads. `images.list` returns a `googleusercontent` preview url that,
  bare, serves a copy scaled to 512px on its long edge; until #772, pull
  wrote those copies, so a pull → apply round trip was never a no-op and
  replaced 512px-or-larger screenshots with their 512px preview (the
  feature graphic, at 512×250, only failed `validate`). Pull now asks the
  host for the original (`=s0`, an undocumented option of that host) and
  checks every downloaded file against the `sha256` `images.list`
  reports: a mismatch fails the pull before anything is written, so if
  the host's url grammar changes, pull fails instead of silently writing
  previews again. The original's url is built by splicing the size option
  out of the url string the API returned, not by re-serialising a parsed
  url, so every other byte survives as sent.
- **An upload announces the type it sniffed.** `edits.images.upload`
  declares `image/*` and answers `application/octet-stream` with a 400
  (#560), so the media type is sniffed from the leading bytes. A type other
  than PNG or JPEG is sent as sniffed rather than refused: the default
  `apply` path has already decoded every file as PNG or JPEG, and under
  `--skip-preflight` Play's 400 then names the type actually sent.

## Implementation notes

- **A prune that keeps the live order deletes in place.** When the local
  gallery is an order-preserving subsequence of the live one and adds
  nothing, `--prune` removes the online-only images by id: no `deleteall`,
  no re-upload. Any other difference rewrites the slot. Either way the diff
  records the net intent: one `delete` per online-only image, one `upload`
  per new local image, one `reorder` only when the kept images change
  relative order.
- **`pull` mirrors each slot it writes, and only those.** Writing a gallery
  that shrank, or a singular slot whose extension changed, removes the stale
  image files of that slot, so a re-`pull` is faithful and `pull` then
  `apply` stays a no-op. It is not a wipe: an unrecognized file and a slot or
  locale absent from the download are left alone, the additive stance of the
  text codec.
- **A downloaded blob that is neither PNG nor JPEG fails the pull**: the codec
  cannot name it, and a corrupt download must not land as `.bin`. Read also
  accepts the `.jpeg` spelling of a hand-written tree, which Write never
  emits.
- **Commands scan, they do not load.** The operator's tree has no size bound,
  so a command lists paths (`Scan`) and reads one image at a time (DESIGN §4,
  Concurrent reads); loading a whole tree into memory is for tests and
  fixtures only.
