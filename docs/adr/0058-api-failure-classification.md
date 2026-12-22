# ADR-0058: API failure classification

## Status

accepted (2026-11-20)

amended (2026-11-20): implementation decisions moved from code comments

amended (2026-11-26): a 2xx body that does not decode is exit 30, and a
request that never left is exit 20 or 1 (#844)

amended (2026-11-26): every decoder and every module-built request follow
those two rules (#917)

amended (2026-11-26): re-decoded listing items and tracks follow them too
(#920)

amended (2026-12-05): a 403 from a disabled API is `API_DISABLED`, still
exit 11 (#991)

amended (2026-12-22): an upload refused for an already used versionCode is
exit 60, not 11 ([ADR-0073](./0073-used-version-code-is-a-state-conflict.md),
#1036)

amended (2026-12-22): a 404 inside a resumable upload session is an expired
session, exit 60, not 20 ([ADR-0056](./0056-media-upload-protocol.md), #1047)

amended (2026-12-22): a non-idempotent write that may have landed has its own
code, and a failed token exchange proves that it did not
([ADR-0074](./0074-write-outcome-unknown.md), #1037)

## Context

Every upstream failure reaches the user as an exit code and, under
`--output json`, a diagnostic code with a `retryable` verdict. The codes and
their meanings are DESIGN §9 and §9.1 (generated from `internal/exit`); this
ADR does not restate them. It records how a failure is sorted into them,
which the generated tables leave out, and the one question a failed write
must answer: may it have been applied? These rules lived in code comments;
the comment purge (the `scripts/lint/comments.py` ratchet) gathers them here.

## Decision

### From HTTP status to exit code

- **The status decides, through one table** (`api.StatusToExitCode`), with the
  exceptions below as the only refinements.
- **A 401 from the API is exit 10**, like a refusal from the token endpoint:
  re-running with the same credential fixes neither.
- **An artifact upload's 400 or 404 is exit 20.** On `bundles.upload` and
  `apks.upload` those statuses mean a malformed artifact (or, for an APK, an
  app that requires an AAB), a client-side problem, not the generic 30. Auth
  (403), conflict (409), 5xx and transport failures still win over this hint:
  a 403 on an upload is an auth problem, unless its message says the
  versionCode is already used
  ([ADR-0073](./0073-used-version-code-is-a-state-conflict.md)). The 404 is
  the one that answers the opening of the upload; once a resumable session is
  open, a 404 means it expired
  ([ADR-0056](./0056-media-upload-protocol.md)).
- **An operator hint never moves an exit code.** The wrappers that attach
  the canonical hints to a 403 or 404 on the package axis carry no exit code
  of their own; the wrapped `*api.Error` stays authoritative through the
  `exit.Coder` chain. Command groups keep only their domain wording (a review
  id, an order, a track) and fall back to the shared hints for the generic
  package cases.
- **An addressed resource that a 200 listing does not contain is a
  not-found, exit 30.** Where the API has no `get` (a member is found by
  filtering `users.list`), the call succeeds, but addressing something that
  does not exist is still a not-found, as for `tracks view` and `apps view`.
- **`editAlreadyExists` keeps the status's code.** On a 400 it exits 30, with
  the conflict hint; Google has shipped the same reason on a 429, which keeps
  its 60 (retry with backoff) rather than being downgraded
  ([ADR-0006](./0006-apps-add-validates-via-api.md)).
- **`releases promote` from an empty source track is exit 2**, not the exit 30
  of an absent resource: the user named a track that holds nothing to promote,
  an input error the API was never asked about. `rollout`, `halt`, `resume` and
  `complete` on a track with no matching release stay exit 30.

### From exit code to diagnostic code

- **The 400 and 404 refinements apply only on exit 30.** The artifact uploads
  remap those statuses to exit 20 (a malformed artifact); there
  `VALIDATION_FAILED` is the truthful code, and `NOT_FOUND` or
  `INVALID_ARGUMENT` would mislead.
- **A 403 from a disabled API is `API_DISABLED`, not `PERMISSION_DENIED`.**
  When the API is disabled in the service account's Cloud project, Google
  answers 403 with the legacy reason `accessNotConfigured` and a
  `google.rpc.ErrorInfo` detail of reason `SERVICE_DISABLED`; either one
  marks it. The fix is to enable the API in that Cloud project, not to grant
  access in Play Console, so a consumer acts differently and the code earns
  its place ([ADR-0044](./0044-structured-diagnostic-codes.md)). The exit
  code stays 11, the bucket of every 403, and exit 11's meaning names both
  causes. The `ErrorInfo` reason joins `reasons[]` after the legacy ones,
  without duplicates, so a body that carries only the newer format is
  recognised too.
- **The disabled-API hint replaces the not-invited one wherever it was
  attached.** The command groups wrap every 403 in their "grant access in
  Play Console" wording; `kernel.Run`, which every API command goes
  through, rewraps a disabled-API failure so the message leads with the
  enablement step and Google's own text, and `auth doctor` gives the same
  step. The wrapped chain stays
  underneath, so exit code and diagnostic code are unchanged by the
  rewording.

### Failures without a status

- **A credential refusal is recognised by its RFC 6749 error code, not its
  status.** Google answers a deleted or disabled key, a bad JWT signature or a
  skewed clock with HTTP 400 `invalid_grant`, not 401, so the status alone
  misses the most common refusal. The error code is read from the body
  ([ADR-0062](./0062-credential-exposure.md), the token exchange).

- **A cause that carries its own exit code wins over the network bucket.**
  When the token exchange is refused, `oauth2.Transport` fails the request
  before it leaves, so the auth error (exit 10) arrives as a transport error;
  it must not surface as a retry-safe 50.
- **A 2xx whose body breaks mid-read is exit 50.** The server answered; the
  network failed (a reset, a deadline firing mid-body), so the failure joins
  the retry-safe bucket. The error is classified as a body-read failure (the
  Cloud Storage client gives it status 0), never from the 2xx already
  received.
- **A 2xx body that reads whole but does not decode is exit 30**, not
  retryable. The API answered something gplay cannot read, and a re-run gets
  the same body. The same holds for a body that decodes but lacks a field
  gplay needs (an Edit ID, a product's identity). Every decoder builds the
  error with `api.DecodeFailure`, which keeps the 2xx status received, or 200
  when the caller no longer has it; no module stamps a status of its own.
  Code that re-decodes an item of a listing or a track already read
  (monetization, rollout) is such a decoder: it names the read the item
  came from with an `api.Source`.
- **A request that fails before it is sent is exit 20 or 1.** A request body
  that cannot be opened is a local file problem, exit 20
  ([ADR-0056](./0056-media-upload-protocol.md)). A request that cannot be
  built (a URL template missing a parameter, a body that does not encode) is
  exit 1: nothing was sent, and a retry builds the same request. Neither is
  the network's retry-safe 50. A module that builds a body or a URL itself
  reports the failure with `api.BuildFailure`, the same kind the executor
  builds.
- **`auth doctor` watches the transport itself** to tell "never answered"
  from a key that could not be used. The jwt flow flattens the transport error
  with `%v` before returning it, so the error chain alone cannot draw that
  line. `RoundTrip` returns once the headers are in, so the body read is
  watched too: a read that dies after a 200 (a timeout, a reset) is the same
  "never answered". That case exits 50, and a token endpoint that answers 5xx
  or 429 exits 40 or 60 like any API answer; only a refusal of the credential
  exits 10 (#1043).
- **A local file that is not a regular file is exit 20** (`LocalIOError`),
  never a transport 50 ([ADR-0056](./0056-media-upload-protocol.md)).
- **A Store image file that cannot be read after the scan is a `--dir`
  failure, exit 20.** `metadata images apply` lists the tree, then reads each
  image just before it needs it (DESIGN §4), so a file removed or made
  unreadable in between fails as it did when the whole tree was loaded
  upfront, not as an API error.
- **An image host's error is its status alone.** The `googleusercontent` host
  `metadata images pull` downloads from does not answer with Google's error
  envelope, so the message is built from the status. A 2xx that never
  arrived whole (cut mid-body, or past the image cap of
  [ADR-0057](./0057-bounded-responses-and-pagination.md)) is not the host's
  answer and carries no status: exit 50.
- **A downloaded image whose sha256 is not the stored one is exit 1.** Neither
  the network nor the API failed, and a retry would fetch the same bytes, so
  neither the retry-safe 50 nor an API code fits.

### Could the write have landed?

- **Only two outcomes prove a failed write was not applied**: a 4xx (429
  included: the request was refused before the write path; one that answers a
  probe after an upload's last byte says nothing about that byte), or a request that
  never left the machine. `api.NeverSent` draws the second line: a request
  that failed to build or whose body could not be opened, a failed token
  exchange, a DNS failure or a dial failure. Any other transport failure
  may have reached Google's write path, and a 5xx or a broken 2xx body may
  have been applied.
- **The same line serves every caller that must answer the question**: the
  `--retry` transport before replaying a non-idempotent write, `edits.commit`
  before reporting `COMMIT_OUTCOME_UNKNOWN`
  ([ADR-0059](./0059-edit-lifecycle-implementation.md)), every other
  non-idempotent write before reporting `WRITE_OUTCOME_UNKNOWN`
  ([ADR-0074](./0074-write-outcome-unknown.md)), and the split monetization
  batches. `--retry` is narrower on one point: it does not replay a write whose
  token exchange failed on the network.
- **A batch split into several calls reports three sets** when one call
  fails: the items of the calls Play accepted, of the failing call, and of the
  calls never sent, plus whether the failing call may have been applied all
  the same. The error wraps the failing call's, so the exit code and the
  envelope stay the API's.
### Which requests `--retry` may send twice

DESIGN §8 sets what `--retry` retries; these are the rules for deciding that
a replay is safe.

- **Idempotency is a per-method fact declared in `internal/apiregistry`**,
  next to the verb and URL it derives from, not guessed from the path. A
  newly registered POST is non-idempotent until someone argues otherwise in a
  reviewed diff.
- **The verb sets the default.** GET, HEAD, PUT and DELETE are idempotent by
  HTTP semantics, and Google's PATCH (an update of the fields its mask names,
  `allowMissing` included) converges to the same state when sent twice. POST
  is not, and a verb gplay does not send is treated as not idempotent rather
  than guessed.
- **An allowlist of POSTs a replay cannot hurt** overrides the default, each
  entry justified: an entry is a promise that `--retry` may send the call
  twice. Read-shaped POSTs (a query riding a body, such as the vitals
  queries) qualify, and so does `edits.insert`: an Edit changes nothing until
  committed, so a duplicate opened by a replay is never used and expires.
  Leaving it out would make every Edit-scoped command lose `--retry` on its
  first call.
- **A refused token exchange is never replayed.** `oauth2.Transport` mints
  the token inside `RoundTrip`, so a revoked key surfaces as a transport
  error; replaying it re-sends a dead credential N times before failing the
  same way.
- **Backoff keeps a growing floor.** The delay is drawn from `[d/2, d]`
  rather than `[0, d]`, so successive waits still increase while the jitter
  breaks up synchronised retries.
- **A replayed request re-reads its body.** `net/http` derives `GetBody` and
  `ContentLength` only for in-memory readers, so a streamed body sets both
  itself: a replay reopens the source, and an upload is not sent chunked.

## Consequences

- A new failure inherits its code from the status and the cause it carries,
  with no dispatcher to extend (DESIGN §9.1).
- Unknown is the safe answer: a failure the rules cannot place on the "never
  applied" side is reported as possibly applied, and the user is told to
  check before re-running.
