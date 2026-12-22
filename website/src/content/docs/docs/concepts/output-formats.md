---
title: Output formats
description: "TTY-aware output in gplay: table for humans, JSON as raw API pass-through for machines, Markdown for docs and agents, and a strict stdout/stderr split."
sidebar:
  order: 4
---

Every read command renders its result in one of three **formats**, selected
with `--output table|json|markdown`. Without the flag, `GPLAY_DEFAULT_OUTPUT`
(same three values) applies; without either, the default is `auto`:

- `CI` set (any non-empty value) → `json`
- stdout is not a TTY (piped) → `json`
- otherwise → `table`

So the same command prints a human table in your terminal and clean JSON in
a pipe or CI, with `--output` as the explicit override when the
auto-detection isn't what you want (e.g. behind `tee`).

One command prints a single value meant for a shell assignment, so its
default is the bare value everywhere: `gplay releases version-code next`
prints the integer unless `--output` is given, in CI, in a pipe and whatever
`GPLAY_DEFAULT_OUTPUT` says.

## `json` is API pass-through

For commands that wrap a Google Play Developer API call, `--output json`
returns the **API's native response shape**, including its per-endpoint
envelope (`{"reviews": [...]}`, `{"tracks": [...]}`). gplay adds no custom
envelope: the official Google API documentation *is* the schema
documentation for gplay's JSON output.

Where no single API response exists to mirror, the JSON shape is gplay's own.
The main cases:

- **No API call**: `apps list` (a local registry; there is no `apps.list`
  endpoint), `auth list` and `auth status`, and the offline reference commands
  (`team permissions`, `schema`).
- **A report on several calls**: `auth doctor`.
- **CSV exports**: `reviews history` and the `reports` commands.
- **Several API responses in one answer**: `apps audit`, `vitals health`,
  `releases gate`, `releases version-code next`, and the diffs of
  `metadata apply`, `metadata images apply`, `iap apply` and
  `subscriptions apply`.
- **Previews**: what `--dry-run` prints.

## Control-sequence sanitization (human formats only)

API strings are often user-generated (review text, store-listing copy). The
`table` and `markdown` renderers strip ANSI escape sequences and control
characters from every cell, so a hostile value can't inject colour, cursor,
or terminal-title sequences into your terminal or CI log. The stripping is
rune-based, so accents, CJK, and emoji pass through untouched.

`--output json` is **never** sanitized: machine consumers get the bytes
verbatim (that's the pass-through promise). Fidelity lives on the JSON path,
safety on the human path.

## `table`

Columns are chosen for readability, not pass-through. On the commands that take
`--columns col1,col2,...`, the flag picks them, and `--help` documents the
default ones.

## `markdown`

A real renderer, not `table` with pipes: tabular data renders as a Markdown
table, status output as `- **Field**: value` lines, and checklists
(`auth doctor`) as GitHub-style task lists. Useful for PR comments, docs,
and chat agents.

## stdout vs. stderr

The split is strict and scriptable:

- **stdout** carries data only: the requested output, nothing else.
- **stderr** carries logs, warnings, and errors. `--verbose` (short form
  `-v`) adds info-level flow steps (the Edit ID, the deduced versionCode,
  each API call) and works in any position: `gplay --verbose auth status` or
  `gplay auth status --verbose`.

Errors are **never** pass-through. A human-readable line always goes to
stderr. Under `--output json`, a failing command *additionally* writes one
structured envelope to **stdout**, so an agent or CI consumer can branch on
the failure without scraping stderr:

```json
{
  "error": {
    "code": "EDIT_ALREADY_EXISTS",
    "exitCode": 60,
    "retryable": false,
    "operation": "edits.insert",
    "resource": { "kind": "package", "id": "com.example.app" },
    "package": "com.example.app",
    "message": "edits.insert on com.example.app: edit already exists (HTTP 409) [reason: editAlreadyExists]",
    "reasons": ["editAlreadyExists"]
  }
}
```

- `code`, `exitCode`, `retryable` and `message` are always present.
- `code` is the stable diagnostic code, the field to branch on: it tells apart
  failures that share an exit code (see
  [Diagnostic codes](/docs/concepts/exit-codes/#diagnostic-codes)).
- `exitCode` mirrors the process [exit code](/docs/concepts/exit-codes/).
- `retryable` says whether replaying the same command unchanged can plausibly
  succeed; it is written even when `false`.
- `operation` names the API call that failed; it is omitted on a local
  failure, which itself signals that no call was made.
- `resource` names what the failed call addressed, as a `kind` and an `id`.
  The kind tells you which identifier you are looking at: `package`, `app` (a
  numeric Play Console app ID), `developerAccount` (`team`, `customapps`),
  `gamesApplication`, `achievement`, `leaderboard` (`games`) or `bucket`
  (`reviews history`). Omitted when the failure has no target. New kinds may
  be added; existing ones never change meaning.
- `package` appears only when `resource.kind` is `package`, and always holds a
  real Android package name. Before 2.0.0 it also carried developer account,
  games application and bucket ids: read `resource` instead.

For example, a `gplay team users list` that the Play Console refuses:

```json
{
  "error": {
    "code": "PERMISSION_DENIED",
    "exitCode": 11,
    "retryable": false,
    "operation": "users.list",
    "resource": { "kind": "developerAccount", "id": "1234567890123456789" },
    "message": "users.list on 1234567890123456789: The caller does not have permission (HTTP 403)"
  }
}
```
- `reasons` carries the upstream `error.errors[].reason` values when an API
  envelope was parsed; omitted otherwise.
- `requires` names the missing safety flag on an exit-3 refusal; omitted
  otherwise.
- `replacement` names what replaced a verb or flag gplay removed, when the
  usage error is a call to one; omitted on every other failure, a typo of a
  live verb included. It holds `kind` (`command` or `flag`), `removed`, `use`,
  `removedIn` (the gplay version that removed it) and `note`, present only
  when the change is not a pure rename. For a `command`, `removed` and `use`
  are full command paths starting with `gplay`, and `use` already carries any
  argument the removed verb held: replace `removed` by `use` in the failed
  command line and keep the rest. For a `flag`, both are flag names on the
  command that failed:

```json
{
  "error": {
    "code": "USAGE_ERROR",
    "exitCode": 2,
    "retryable": false,
    "message": "unknown flag: --region: removed in 2.0.0, use `gplay subscriptions prices migrate --regions` (--regions takes a comma-separated list or a repeated flag: `--regions US,CA`)",
    "replacement": {
      "kind": "flag",
      "removed": "--region",
      "use": "--regions",
      "removedIn": "2.0.0",
      "note": "--regions takes a comma-separated list or a repeated flag: `--regions US,CA`"
    }
  }
}
```

The [2.0 migration guide](/docs/migration/2.0/) lists every removed verb and
flag.

The envelope covers CLI misuse too (an unknown or repeated flag, a missing or
stray argument, an unknown subcommand), with `"code": "USAGE_ERROR"` and exit
`2`. The one failure without it is an invalid `--output` value itself: no
format is known there.

Under `table` / `markdown` a failure leaves stdout empty: the error goes to
stderr only. The envelope shape is part of gplay's public contract.

## Related

- [Exit codes](/docs/concepts/exit-codes/)
- [gplay for AI agents](/docs/agents/agent-guide/)
