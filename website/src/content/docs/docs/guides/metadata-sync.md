---
title: Metadata sync
description: "Keep Google Play store listings and images in git with gplay: pull the live store front, validate offline, preview with dry-run, and apply additively."
sidebar:
  order: 3
---

`gplay metadata` treats your store front as code: per-locale listing text
and store images live in a directory you commit, review, and apply. The
[metadata model](/docs/concepts/metadata-model/) page covers the semantics;
this is the working loop.

## First sync: pull what's live

```sh
gplay metadata pull                  # text listings → ./metadata
gplay metadata images pull           # store images  → ./metadata/<locale>/images
git add metadata && git commit -m "snapshot store front"
```

`pull` writes one directory per locale with `title.txt`,
`short_description.txt`, `full_description.txt`, optional `video.txt`. These
are the names `fastlane supply` uses, so an existing fastlane tree drops in.

## Edit, validate, preview

```sh
$EDITOR metadata/en-US/full_description.txt

# Offline checks: field limits (30/80/4000 chars), locales, file shape.
gplay metadata validate

# Exactly what would change: reads the live listings, publishes nothing.
gplay metadata apply --dry-run
```

`validate` checks locale codes against
[Google's list](https://support.google.com/googleplay/android-developer/answer/9844778).
An unknown code fails unless you pass `--allow-locale`. Eight codes that are
off the list, such as `he-IL` (listed as `iw-IL`), pass with a warning.

A directory without any locale also passes, with a warning on stderr that
nothing was checked: look for it when `--dir` points one level too high. The
same goes for `gplay metadata images validate`.

## Apply

```sh
gplay metadata apply --confirm
```

`apply` is **additive**: it upserts the locales and fields present on disk
and never deletes anything by omission. A locale live on Play but absent
locally is reported, not touched. To actually delete online-only locales,
opt in with `--prune` (it still refuses to remove the app's
default-language listing).

Remember the missing-vs-empty rule: deleting a *file* means "stop managing
this field"; an *empty file* means "clear this field online".

## Images

```sh
gplay metadata images list                    # live slots and hashes
gplay metadata images validate                # offline: types, extensions
gplay metadata images apply --dry-run         # diff by content hash
gplay metadata images apply --confirm
```

Images reconcile per slot (`icon`, `featureGraphic`, screenshot galleries…)
by SHA-256: identical content and order → no-op; a different order → the
gallery is cleared and re-uploaded in filename order. Removing online-only
images from a managed slot is the separate destructive mode
`images apply --prune`. Without `--prune`, a gallery that also holds
online-only images keeps its order on Play: a slot whose order differs is
reported as `outOfOrder`, with the reason.

## In CI

A metadata job fits naturally next to your release job:

```yaml
- run: gplay metadata validate
- run: gplay metadata apply --dry-run --output json
- run: gplay metadata apply --confirm
```

## Related

- [The metadata model](/docs/concepts/metadata-model/)
- [`gplay metadata` reference](/docs/reference/metadata/)
- [Migrating from fastlane supply](/docs/migration/fastlane-supply/)
