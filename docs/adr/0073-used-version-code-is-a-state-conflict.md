# ADR-0073: An already used versionCode is a state conflict, exit 60

## Status

accepted (2026-12-22)

Amends [ADR-0058](./0058-api-failure-classification.md): a `403` on an artifact
upload is an authorization problem unless Google's message says the
versionCode is already used.

## Context

Google answers the upload of an artifact whose versionCode it already holds
with HTTP `403`, status `PERMISSION_DENIED` and one of two messages: "APK
specifies a version code that has already been used" or "Version code N has
already been used". gplay mapped every upload `403` to exit `11` and
`PERMISSION_DENIED`, whose documented meaning is that the Account is not
invited on the app. One of the most common CI failures therefore sent people
to the Play Console permissions page. Re-running an upload after a commit
whose outcome was unknown gets the same answer when the first run did publish
([#1036](https://github.com/PollyGlot/google-play-cli/issues/1036)).

## Decision

- **The case has its own diagnostic code, `VERSION_CODE_ALREADY_USED`, exit
  `60`, not retryable.** The request conflicts with what Play already holds;
  nothing is wrong with the Account. Exit `20` was the other candidate, but
  the file is well-formed, and the same file would have been accepted before
  the versionCode was taken.
- **It is recognised by the operation and Google's message.** The operation
  must be `bundles.upload` or `apks.upload`, the message must carry one of the
  two known wordings (case ignored), and the status must be a `4xx`. The
  envelope's status says `PERMISSION_DENIED` for both causes, so only the text
  tells them apart. The status is not pinned to `403`: with that text, a `400`
  would not be a malformed artifact either.
- **An unknown wording falls back to the status.** If Google rewords the
  message, the failure returns to exit `11`: a less helpful answer, never a
  real permission problem reported as a used versionCode.
- **The error names both ways out**: read the track to see whether an earlier
  run already released the versionCode, or rebuild with the one
  `gplay releases version-code next` prints. gplay does neither by itself.

## Consequences

- Observable change: this failure moves from exit `11` to `60`, and its code
  from `PERMISSION_DENIED` to `VERSION_CODE_ALREADY_USED`. It ships as a fix,
  because the previous answer contradicted the documented meaning of exit
  `11`. A script that matched `11` to detect a used versionCode must match the
  new code. Neither value was retry-safe, so retry loops behave the same.
- The catalog only grows
  ([ADR-0044](./0044-structured-diagnostic-codes.md)); the meaning of exit `60`
  is unchanged.
- The two wordings are upstream text with no contract. The tests pin them, and
  a new one is added to the match when it is seen.
