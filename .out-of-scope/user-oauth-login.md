# User OAuth login

gplay has no browser or device-flow login for a human Google user. An Account
is a service account.

## Why this is out of scope

A user login would only unlock surfaces that refuse service accounts: the
Android Developer Console API and Games Services Management, the latter already
excluded by [ADR-0049](../docs/adr/0049-user-auth-only-apis-excluded-by-nature.md).
It needs an OAuth client for a public CLI, refresh-token storage and a second
kind of Account, and it has no use in CI.

Checking whether a package is registered for Android developer verification
needs no user login; that part is tracked in #1056.

## Prior requests

- #987: "Parking: user OAuth login (Android Developer Console API, Games
  Services Management)"
