# ADR-0074: A write that may have been applied is never announced as retryable

## Status

accepted (2026-12-22)

Amends [ADR-0044](./0044-structured-diagnostic-codes.md) and
[ADR-0058](./0058-api-failure-classification.md).

## Context

`orders refund`, `customapps create` or a `games` create that got a `5xx`, or
lost its connection after sending, was reported as `UPSTREAM_UNAVAILABLE` or
`NETWORK_ERROR` with `retryable: true`. `--retry` refuses to replay exactly
these calls, because they may have been applied. The envelope is the documented
authority on retrying, so an agent that obeyed it could refund or create twice
([#1037](https://github.com/PollyGlot/google-play-cli/issues/1037)). Only
`edits.commit` had an answer, `COMMIT_OUTCOME_UNKNOWN`.

## Decision

- **A new code, `WRITE_OUTCOME_UNKNOWN`, not retryable, covers every other
  non-idempotent write that may have been applied.** Exit codes do not move:
  `40` or `50`, and for an upload never confirmed after its last byte, `60` or
  `30`. `COMMIT_OUTCOME_UNKNOWN` keeps its meaning, since codes are frozen.
- **The idempotency flag of `internal/apiregistry` decides, for `--retry` and
  for `retryable` alike.** A failed `api.Error` carries the method it called. A
  test walks the whole registry and compares `retryable` with what `--retry`
  replays.
- **An entry of the registry names the command that shows whether the write
  landed** (`Check`), and the message quotes it. A test refuses a non-idempotent
  method that has neither a `Check` nor a place in the list of writes nothing
  reads back. For those the message sends to the Play Console. `customapps
  create` is one of them: the API has no read, and an app missing from
  `apps accessible list` would not prove that it was not created.
- **A write staged in an implicit Edit keeps its retryable code.** The Edit was
  opened for this command and never committed, so nothing is live whatever
  happened to the upload, and a re-run opens another Edit. Without this rule a
  `503` during `releases upload` would stop being retryable, for a risk that does
  not exist. In an explicit Edit the write may be staged, and a re-run could
  stage it twice: it is unknown, and the message explains how to drop the Edit.
- **A failed token exchange proves that the write never left**, a network
  failure included. The OAuth2 library flattens that error to text, so
  `token.ExchangeError` marks it. Without the mark, `orders refund` run offline
  would claim that the refund may have gone through.
- **In a resumable session, the last chunk decides, not the failure.** Google
  creates the resource when it holds every byte. Before the last chunk leaves,
  nothing can have been created, so a failure keeps its own code, the request
  that opens the session included. Once the last
  chunk may have arrived and its answer is missing, every later failure of the
  session is unknown: a `5xx`, a dial error, a `429`, or a `404`
  (`UPLOAD_SESSION_EXPIRED` otherwise,
  [ADR-0056](./0056-media-upload-protocol.md)), because a session also
  disappears after the upload finished. A `308` that acknowledges fewer bytes
  than the file holds, or a refusal of the last chunk (`4xx` other than `404`
  and `408`), settles the question again. The error message tells to run the
  upload again only when that is safe.

## Consequences

- Observable change: `code` and `retryable` differ for these failures, and the
  message starts with what to check. A loop keyed on `retryable` stops where it
  used to re-send the write. A loop keyed on the exit code alone is unchanged,
  and still unsafe.
- The rule is conservative. The state changes of `iap apply` and
  `subscriptions apply` are POSTs, so they are reported as unknown although a
  second run converges: `--dry-run` shows what is left.
- `--retry` replays nothing more than before.
