---
title: Exit codes
description: "gplay's semantic exit code taxonomy: which failures are retry-safe (API 5xx, network) and which are terminal, so CI scripts and agents can decide without parsing error text."
sidebar:
  order: 5
---

gplay's exit codes are **semantic**: the code alone tells a script or an
agent whether retrying can help, without parsing error messages.

<!-- BEGIN GENERATED exit-codes (make docs-update) -->
| Code | Meaning | Retry-safe? |
| --- | --- | --- |
| `0` | Success | n/a |
| `1` | Generic error (fallback when nothing more specific fits) | No |
| `2` | CLI misuse (unknown flag, bad value, repeated single-value flag, wrong number of positional args) | No |
| `3` | Safety flag required: well-formed, but a named --confirm/--grant-admin is missing; the message names it | Re-run with the named flag |
| `4` | Denied by environment policy (GPLAY_READONLY): a mutating command was refused | No; not resolvable by a flag, change the environment |
| `10` | Authentication failure (SA invalid, token refused, scope missing, no developer-id) | No |
| `11` | Authorization (403: SA not invited on the app/account, or the API disabled in its Cloud project) | No |
| `20` | Client-side validation (malformed AAB, unknown locale, ...) | No |
| `30` | API 4xx other than auth/perms (not found, conflict, gone, ...), or a 2xx body gplay cannot decode | No |
| `40` | API 5xx (upstream temporarily unhealthy) | **Yes** |
| `50` | Network (timeout, DNS, refused) | **Yes** |
| `60` | State conflict (open edit, rate-limited, ambiguous target, ...) | Sometimes |
| `70` | Findings present (a check command completed and reported drift, or `releases gate` halted a degraded release; NOT an error) | No |
| `71` | Insufficient data (a check command completed but had too little data to reach a verdict, and wrote nothing; NOT an error) | No; re-run once more data is reported |
<!-- END GENERATED exit-codes -->

This table is generated from the catalog in the binary (`internal/exit`), the
same one `gplay exit-codes` prints, and a test fails the build when the two
disagree.

Two details the one-line catalog entries leave out: exit `10` also covers a
token refused by the API itself (an HTTP `401`), and exits `40` and `50` are
retryable except for an Edit commit, or another write that is not safe to send
twice, whose outcome is unknown (below).

## Diagnostic codes

An exit code says which *bucket* a failure fell into; a **diagnostic code**
says which failure it was. Under `--output json` every failure carries one in
the error envelope's `code` field, next to a `retryable` bit, so an agent
branches on `EDIT_ALREADY_EXISTS` instead of matching the word "already" in the
message (see [Output formats](/docs/concepts/output-formats/)).

<!-- BEGIN GENERATED diagnostic-codes (make docs-update) -->
| Code | Exit | Retryable | Meaning |
| --- | --- | --- | --- |
| `GENERIC_ERROR` | `1` | No | Unclassified failure (no typed exit code); consult the message |
| `USAGE_ERROR` | `2` | No | CLI misuse: unknown flag, bad value, wrong number of positional args |
| `SAFETY_FLAG_REQUIRED` | `3` | No | A named safety flag is missing; re-run with the flag in `requires` |
| `POLICY_READONLY` | `4` | No | Refused by the read-only environment policy; not resolvable by a flag |
| `AUTH_FAILED` | `10` | No | Authentication failed: no Account, invalid credential, token refused |
| `PERMISSION_DENIED` | `11` | No | Authorization failed (403): the Account is not invited on this app |
| `API_DISABLED` | `11` | No | Authorization failed (403): the Google API is disabled in the service account's Cloud project; enable it under APIs & Services → Library |
| `VALIDATION_FAILED` | `20` | No | Client-side validation rejected the input before the API accepted it |
| `TARGET_SDK_BELOW_REQUIREMENT` | `20` | No | The artifact's targetSdkVersion is below the API level Google Play requires today for its form factor; a warning, refused under --strict-preflight |
| `NATIVE_LIB_NOT_16KB_ALIGNED` | `20` | No | A 64-bit native library in an artifact targeting API level 35 or higher is not aligned for 16 KB memory pages; a warning, refused under --strict-preflight |
| `INVALID_ARGUMENT` | `30` | No | The API rejected the request as malformed (400) |
| `NOT_FOUND` | `30` | No | The API found no such package, track, Edit or resource (404) |
| `BASE_PLAN_NOT_DRAFT` | `30` | No | The API refused to delete a base plan that is not DRAFT; keep it in the file with state: INACTIVE instead |
| `OFFER_NOT_DRAFT` | `30` | No | The API refused to delete a subscription offer that is not DRAFT; keep it in the file with state: INACTIVE instead |
| `API_ERROR` | `30` | No | Other API 4xx rejection, or a 2xx body gplay cannot decode |
| `UPSTREAM_UNAVAILABLE` | `40` | **Yes** | The API is temporarily unhealthy (5xx); retry |
| `NETWORK_ERROR` | `50` | **Yes** | Network failure with no HTTP response: timeout, DNS, refused |
| `COMMIT_OUTCOME_UNKNOWN` | `50` | No | An Edit commit failed after it was sent (timeout, reset or 5xx, exit 50 or 40) and may be live; check the live state before re-running |
| `WRITE_OUTCOME_UNKNOWN` | `50` | No | A write that is not safe to send twice (a create, a refund, an upload) failed after it was sent (timeout, reset, 5xx, or an upload never confirmed after its last byte; exit 50, 40, 60 or 30) and may have been applied; check as the message says before re-running |
| `STATE_CONFLICT` | `60` | No | Remote state conflicts with the request (409) |
| `EDIT_ALREADY_EXISTS` | `60` | No | An Edit is already open on this package; commit or delete it first |
| `EDIT_EXPIRED` | `60` | No | The pinned Edit expired; clear its pin with `gplay edits discard`, then begin a new Edit and replay the mutation |
| `VERSION_CODE_ALREADY_USED` | `60` | No | The uploaded artifact's versionCode is already used on Google Play; build with a higher one (`gplay releases version-code next` prints the next free value) |
| `UPLOAD_SESSION_EXPIRED` | `60` | **Yes** | The resumable upload session expired before the upload finished; run the upload again, it restarts from the first byte |
| `RATE_LIMIT_EXCEEDED` | `60` | **Yes** | Rate or quota limit exceeded; back off and retry |
| `FINDINGS_PRESENT` | `70` | No | A check command completed and reported findings (releases gate: halted a degraded release); not a failure |
| `INSUFFICIENT_DATA` | `71` | No | A check command completed but had too little data to reach a verdict, and wrote nothing; not a failure, re-run once more data is reported |
<!-- END GENERATED diagnostic-codes -->

The Exit column is the *canonical* bucket, not a promise of equality: a few
wrapped errors keep a narrower exit code, and the envelope's own `exitCode` is
authoritative for a given failure. Codes are append-only: a new failure mode
earns a new code, an existing one is never renamed or repurposed. The same
catalog is available offline, `gplay exit-codes` for a person and
`gplay schema --codes --output json` for a program.

## Built-in retry with `--retry`

The transient classes (`40`, `50`, and a rate-limited `60`) are exactly what
the global `--retry N` flag handles for you, so you rarely need a hand-rolled
loop:

```bash
# Retry transient failures up to 3 times with exponential backoff + jitter
# (429 honors Retry-After). With --retry, --timeout bounds each attempt.
gplay releases upload app.aab --track internal --retry 3 --timeout 2m
```

`--retry` defaults to `0` (no retry). It **never** retries non-transient 4xx
(auth, validation) or `edits.commit`, where a duplicate commit could
double-publish, and it replays a non-idempotent write (an upload, a create, a
refund) only when the request provably never reached Google, so it is safe to
leave on. `Retry-After` is honoured up to the 30s maximum backoff. `--timeout` defaults to 60s for
control-plane calls and is unbounded for uploads; with `--retry` it becomes
a per-attempt bound. A deadline-exceeded failure maps to exit `50`, so the
same wrapper that retries a network blip retries a timeout, except a timeout
on an Edit commit or on another write that is not safe to send twice, whose
outcome is unknown (below).

## Hand-rolled retry across commands

When you need shell-level control (retrying across *separate* commands, or
adding alerting), branch on the exit code yourself:

```bash
for attempt in 1 2 3; do
  gplay releases upload app.aab --track internal
  code=$?
  case $code in
    0)     exit 0 ;;
    40|50) echo "transient (exit $code), retrying..."; sleep $((attempt * 10)) ;;
    *)     exit $code ;;
  esac
done
exit 1
```

## An Edit commit whose outcome is unknown

Committing an Edit is the one step where "retry-safe" does not hold. When the
commit fails after the request was sent (a timeout, a reset, a 5xx), Google
may have applied it. gplay keeps the exit code (`50` or `40`) but tells you
it is not a blind retry: the error says the commit may be live, and the
`--output json` envelope carries `"code": "COMMIT_OUTCOME_UNKNOWN"` with
`"retryable": false`. Check the live state before re-running:
`gplay releases list` (or the Play Console) after a write command, or
`gplay edits status --live` after `gplay edits commit` (an Edit that is gone
was most likely committed). Re-running an upload that did publish fails on
the already-used version code (below), which the loop above would report as a
failed release.

So the exit code alone is not the authority on retrying: under
`--output json`, the envelope's `retryable` field is, for the failure at
hand. A script that reads only the exit code must treat a `50` or `40` from a
commit, or from one of the writes of the next section, as unknown.

The same holds for an interrupted command. `SIGINT` or `SIGTERM` makes gplay
discard its implicit Edit and exit `50`, and the last stderr line names the
signal (`gplay: interrupted by SIGINT`). Under JSON output (`--output json`, or
the default when stdout is not a terminal) the envelope still comes out, and
describes what the signal cut. A signal during an upload gives
`"code": "NETWORK_ERROR"` with `"retryable": true`: nothing was
committed, so re-running is safe. A signal while the commit is in flight gives
`"code": "COMMIT_OUTCOME_UNKNOWN"` with `"retryable": false`, the same as a
`--timeout` that expires or a connection dropped during the commit: check the
live state before re-running. Under `--output table`, stdout stays empty and
the stderr line above the interrupt line says the commit "may have been
applied".

## A write that may have been applied

Some other writes are not safe to send twice either: a second `orders refund`,
`customapps create` or `games achievements create` could refund or create twice.
When one of them fails after the request was sent (a timeout, a reset, a 5xx),
gplay keeps the exit code (`50` or `40`) and reports `WRITE_OUTCOME_UNKNOWN`
with `"retryable": false`. The message names the command that shows whether the
write landed:

```json
{
  "error": {
    "code": "WRITE_OUTCOME_UNKNOWN",
    "exitCode": 40,
    "retryable": false,
    "operation": "orders.refund",
    "resource": { "kind": "package", "id": "com.example.app" },
    "package": "com.example.app",
    "message": "the write may have been applied before the failure; do not re-run blindly, check with `gplay orders view` first: orders.refund on com.example.app: The service is currently unavailable. (HTTP 503)"
  }
}
```

Where gplay has no command that reads the result back (`customapps create`, for
example), the message sends you to the Play Console. These failures stay
retryable:

- a DNS failure, a refused connection or a token exchange that failed for a
  passing reason, because the write never left the machine (a refused credential
  exits `10`: fix the key first);
- a `429`, because Google refused it (after the last byte of an upload it proves
  nothing, and gplay then reports `WRITE_OUTCOME_UNKNOWN`);
- a write inside an Edit that gplay opened for the command itself (an upload in
  `releases upload`), because that Edit was never committed: nothing is live.
  With an Edit you opened with `gplay edits begin`, the write may be staged
  there, so it is reported as unknown.

gplay up to 2.9.0 reported these cases as `UPSTREAM_UNAVAILABLE` or
`NETWORK_ERROR` with `"retryable": true`.

## A versionCode that is already used

Google Play never accepts the same versionCode twice. Google answers such an
upload with a `403`, the status of a missing permission, but the Account is
fine: gplay exits `60` with `"code": "VERSION_CODE_ALREADY_USED"` and
`"retryable": false`. Either an earlier run already released the artifact
(check with `gplay releases list`), or the build needs a higher versionCode,
which [`gplay releases version-code next`](/docs/guides/ci-cd/#pick-the-next-free-versioncode)
prints. Any other `403` on an upload is exit `11`.

gplay up to 2.9.0 reported this case as exit `11`, `PERMISSION_DENIED`. A
script that matched on those should match on `VERSION_CODE_ALREADY_USED`.

## An upload cut in the middle

An artifact upload recovers on its own, with or without `--retry`. After a
network error, a 5xx, a 408 or a 429 during the transfer, gplay asks Google how
many bytes it holds and continues from there. It waits between attempts
(`Retry-After` is honoured up to 30s) and gives up after eight in a row
without progress: a rate limit then exits `60` with `RATE_LIMIT_EXCEEDED`.

Google can also drop the upload session before the last byte. gplay then exits
`60` with `"code": "UPLOAD_SESSION_EXPIRED"` and `"retryable": true`: run the
upload again, it restarts from the first byte. If `customapps create` had already
sent its last byte, the app may exist: the code is then `WRITE_OUTCOME_UNKNOWN`,
exit `60`, not retryable ([above](#a-write-that-may-have-been-applied)). gplay up to 2.9.0 reported this
case as an invalid artifact (exit `20`) on `releases upload`.

## Exit 3: machine-resolvable refusals

Code `3` is designed for agents: the command was valid, but a deliberate
safety acknowledgment is missing (for example `--confirm` on a production
publish, or `--grant-admin` when granting admin). The error message names
the exact flag, so an automated caller can decide to re-run with it. It is a
*resolvable* refusal rather than a dead end.

## Exit 4: environment-enforced refusals

Code `4` is the opposite of `3`: it is **not** resolvable by adding a flag. A
mutating command was refused because `GPLAY_READONLY` is set in the
environment, an authority boundary a harness can impose on an agent
independent of the flags the agent chooses. The fix is to change the
environment, not the command. See
[gplay for AI agents](/docs/agents/agent-guide/).

## Related

- [CI/CD guide](/docs/guides/ci-cd/)
- [gplay for AI agents](/docs/agents/agent-guide/)
- [Stability and the Public contract](/docs/concepts/stability/): exit codes
  are part of the frozen contract, for the commands *not* marked
  `[experimental]`
- [Migrating to 1.0](/docs/guides/migrate-to-1-0/): missing `--confirm`
  refusals moved from `2` to `3`
