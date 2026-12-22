---
title: Reviews
description: "Read recent Google Play user reviews and reply to them with gplay: star filtering, JSON pass-through, and batch replies from a TSV file or stdin."
sidebar:
  order: 4
---

## Listing reviews

```sh
gplay reviews list                       # most recent reviews
gplay reviews list --stars 1-2           # only 1- and 2-star
gplay reviews list --stars 1,3,5         # a set
gplay reviews list --limit 20            # cap the count
```

:::caution[The 7-day window]
The Google Play Developer API only exposes reviews from the **last 7 days**.
gplay prints a `WARN` line to stderr on every run, including an empty
result, so "no output" never silently reads as "this app has no reviews".
For anything older, use `gplay reviews history` (see below).
:::

`--stars` filters **client-side** (the API has no server-side rating
filter), results auto-paginate until exhausted, and `--output json` is the
`{"reviews": [...]}` pass-through reflecting the filtered set.

## Viewing one review

```sh
gplay reviews view REVIEW_ID              # the REVIEW_ID column of `reviews list`
```

`view` is the deep read of a single review: a scalar header (author, star
rating, date, locale, device, app version, reviewId) followed by the
**user↔developer conversation**: the review body and any developer replies
with their dates. `--output json` is the `Review` object verbatim; `--output
markdown` renders a record plus the thread as blockquotes.

Because the API only serves the last 7 days, a `REVIEW_ID` that is unknown
**or has aged out of the window** fails with exit 30 and a message naming the
window. A valid id can still become unfetchable.

## Beyond the 7-day window

`gplay reviews history` reads the monthly review CSVs Google drops in your
Reporting bucket, the only channel that goes further back than the API:

```sh
gplay reviews history                          # latest month present
gplay reviews history --month 2026-03
gplay reviews history --since 2026-01 --until 2026-06   # merged across months
```

It talks to Cloud Storage, not the Developer API, so the service account
needs the *"View app information"* global permission, and gplay mints a
separate read-only storage token for it. The bucket defaults to
`pubsite_prod_rev_<developerId>`; pass `--bucket` when the Console-issued URI
differs. `--output json` emits `{"reviews": [...]}` with stable lowerCamel
field names (the upstream is a CSV file, not a JSON API response, so this is
the one documented exception to pass-through). The subcommand is
`[experimental]`: the bucket layout belongs to Google.

## Replying

```sh
gplay reviews reply --review-id REVIEW_ID --reply "Thanks for the feedback!"
```

## Batch replies

For support workflows (or an agent drafting replies for approval), `reply`
takes a TSV stream: one `<review-id>\t<reply text>` line per reply, `-` for
stdin:

```sh
gplay reviews reply --batch replies.tsv
gplay reviews list --stars 1-2 --output json | my-draft-tool | gplay reviews reply --batch -
```

Blank lines and `#` comments are skipped; replies containing tabs or
newlines use RFC 4180 double-quoting. A reply that **starts** with a quote
needs it too, with each quote inside it doubled; a quote anywhere else is
literal:

```text
REVIEW_ID_1	"""Settings"" crash fixed"
REVIEW_ID_2	The "Settings" crash is fixed
```

A reply that opens with a quote without being fully quoted refuses the whole
batch, naming its line, before anything is posted. Otherwise each line posts
sequentially: a failing line is reported on stderr and does **not** abort the
rest, and the process exits with the highest exit code seen.

Use `--dry-run` to print each planned reply with its text, without calling
the API. Under `--output json` the text is the `replyText` of each result.

## Permissions

Replying requires the *"Reply to reviews"* permission on the service
account in the Play Console. `gplay auth doctor` and the
[service account setup](/docs/getting-started/service-account/) page cover
granting it.

## Related

- [`gplay reviews` reference](/docs/reference/reviews/)
- [Output formats](/docs/concepts/output-formats/)
