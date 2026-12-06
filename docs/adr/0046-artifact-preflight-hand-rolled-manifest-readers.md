# Artifact preflight: hand-rolled manifest readers, refusal at exit 20

## Status

accepted

amended (2026-11-20): implementation decisions moved from code comments

amended (2026-12-05): the preflight also checks Google Play policy, starting
with the target API level, and warns unless `--strict-preflight` asks it to
refuse (#977); the 16 KB page-size check of native libraries joins it
(#978)

## Context

gplay uploaded whatever file it was handed. A wrong path (an APK where an
AAB is expected, a mislabeled zip, a build for another application) was only
rejected by Google after the bytes were sent. With resumable uploads on
150 MB-plus artifacts, that is minutes of wasted transfer, a burned
[Edit](../../GLOSSARY.md), and a `400` whose message is far less specific
than a local check could be. The worst case is not slow, it is wrong: nothing
stopped app A's release from receiving app B's build.

Every fact needed to catch this is inside the file. An AAB and an APK are both
zip containers with distinguishing members, and both carry an
`AndroidManifest.xml` that declares the package name: as an aapt2 protobuf
message in the AAB, as Android binary XML in the APK. Both formats are stable
and documented in AOSP.

Reading them, however, has a cost. The obvious routes are linking
`google.golang.org/api/androidpublisher` (which does not parse artifacts
anyway), vendoring a protobuf runtime plus aapt2's generated `Resources.pb`
types, or shelling out to `aapt2`. The first two contradict
[ADR-0007](./0007-raw-http-not-google-go-sdk.md) and grow the dependency
surface of a binary whose whole distribution promise is one static file; the third makes
a CI job's success depend on an Android SDK gplay does not ship.

The second question was which exit code a refusal carries.
[PRD #448](https://github.com/PollyGlot/google-play-cli/issues/448) proposed
the exit-2 family, reading exit 20 as "the API rejected the artifact".

## Decision

**Preflight before the first byte.** `internal/artifact` exposes two calls,
`Inspect` (what is this file?) and `Preflight` / `Verify` (does it match what
the command promised?). Every upload surface calls it before opening an Edit,
before reserving a resumable session, and before authenticating where the
order allows. It is silent on success: the happy path's output is unchanged.

**Classification by structure, never by extension.** `BundleConfig.pb` or
`base/manifest/AndroidManifest.xml` means an AAB; a root `AndroidManifest.xml`
means an APK; anything else, including a non-zip, is `unknown`, which is a
legitimate expectation (not a failure) on the surface that uploads `.obb`
expansion files.

**Two hand-rolled readers, no new dependency.** A minimal protobuf field
walker for the aapt2 manifest, and a bounds-checked binary-XML chunk walker
for the APK one. Neither recurses, both are fuzzed, and every decompression is
capped (member count, per-member size, total budget) so a crafted artifact
cannot zip-bomb the check that exists to make uploads fast to fail.

**Refusal is exit 20, not exit 2.** `docs/DESIGN.md` §9 defines 20 as
client-side validation and names "malformed AAB" as its example: a preflight
refusal is exactly that, and by construction the API was never reached. The
sibling check these commands already ran (`not a regular file`) exits 20 too, so this keeps one code for
"gplay refused your artifact locally" rather than splitting it in two. (An
artifact whose extension names neither format, `cannot tell APK from AAB by
extension: pass --format apk|bundle`, exits 2 on both `releases upload` and
`releases sharing upload`: that is a usage error, since the fix is a flag.) Exit 2
stays what an automated caller needs it to mean: you typed the command wrong.

**A parser gap never becomes a false refusal.** Whenever gplay cannot answer,
it says so and steps aside instead of concluding. A recognized container whose
manifest will not parse skips the package check; a container past the member
cap is `indeterminate`, a state of its own, and skips the container check too.
Both write a `NOTE:` to stderr and let the upload proceed. The distinction is
load-bearing in both directions: an asset-rich AAB is over the cap and calling
it `unknown` would refuse a legitimate bundle, while on the expansion-file
surface `unknown` is the expectation, so the same conflation would silently
vouch for a file nothing checked.

`--skip-preflight` lifts the container and package checks. It does not lift the
local-file check ("missing", "not a regular file"): those surfaces refused
those paths at exit 20 before this ADR, and an escape hatch that turned a
rehearsal on a never-built artifact into a success would be a regression, not a
restoration.

## Consequences

- A wrong artifact path fails in milliseconds, offline, with a message naming
  expected and found, enough for an agent to self-correct without scraping.
- gplay now owns two parsers for formats it does not produce. They are
  bounded, fuzzed, and read-only, and their failure mode is deliberately
  "shrug and continue", so the blast radius of a gap is a missing check rather
  than a blocked release.
- Test suites for the upload surfaces must build real (if minimal) containers;
  `internal/artifacttest` does that in-test, so no binary fixture enters the
  repo.
- Signature verification, `versionCode` comparisons, and minSdk policy stay
  out of scope: this ADR covers identity and container, not policy. The
  2026-12-05 amendment below admits dated Google Play requirements that the
  manifest alone answers, and nothing else.

## Policy checks (amended 2026-12-05)

Google Play refuses an update whose `targetSdkVersion` is below the level it
requires of the app's form factor
([source](https://developer.android.com/google/play/requirements/target-sdk)).
The fact sits in the manifest the readers already walk, so the preflight
reports it before the first byte is sent
([PRD #976](https://github.com/PollyGlot/google-play-cli/issues/976)).

- **The requirement is data.** `internal/artifact/targetsdk.csv`, embedded in
  the binary, holds one row per form factor, minimum level and effective
  date, each with its source URL. A new Google deadline is a new row; a row
  whose date is still ahead is not enforced, so it can land early.
- **A policy finding warns; refusing is opt-in.** A warning on stderr carries
  a diagnostic code ([ADR-0044](./0044-structured-diagnostic-codes.md)),
  `TARGET_SDK_BELOW_REQUIREMENT`, and the upload proceeds. `--strict-preflight`
  turns every finding into a refusal, exit `20` before any Edit is opened, as
  for any preflight refusal. Warning by default keeps a team that holds a
  Play extension, or ships a permanently private app the requirement exempts,
  shipping; the flag lets a CI job fail in seconds instead of after Google's
  rejection.
- **The flag names the check it hardens.** It pairs with `--skip-preflight`,
  which lifts the same check, so the two read as one concept with three
  settings (off, warn, refuse) and passing both is misuse (exit `2`). It is
  not a `--confirm`-style acknowledgment ([ADR-0017](./0017-write-safety-and-agent-resolvable-refusals.md)):
  it adds a refusal instead of lifting one, so its absence never exits `3`.
  The flag hardens every finding, not one check, so the 16 KB page-size
  check (#978) joins it without a second flag.
- **The form factor comes from required features.** A manifest that
  requires `android.hardware.type.watch`, `android.software.leanback`,
  `android.hardware.type.automotive` or an `android.software.xr.api.*`
  feature gets that form factor's level. A feature declared
  `required="false"` does not count: an app that also runs on phones answers
  to the phone level. Anything else is phone and tablet, and the warning says
  the level was assumed.
- **A parser gap is still never a refusal.** A manifest whose `uses-sdk`
  gplay cannot read (no numeric value, a binary-XML walk that stops before
  `</manifest>`, a malformed child element) yields no target and a `NOTE:`,
  never a finding. A walk cut short could also miss a form-factor feature and
  hold a TV app to the phone level, so a partial walk keeps the package and
  drops the target.
- **Only release surfaces check policy.** `releases upload` does. Internal
  app sharing (`releases sharing upload`), expansion files, `customapps
  create` (permanently private apps are exempt) and `appstore apk upload`
  (a third-party store, not a Google Play submission) do not.

## 16 KB page size (amended 2026-12-05)

From 1 February 2027 Google Play refuses an update that targets API level 35
or higher unless it supports 16 KB memory pages on 64-bit devices: every
`PT_LOAD` segment of a 64-bit native library aligned to at least 16 KB
(`2**14`), and an uncompressed library in an APK starting on a 16 KB
boundary in the zip
([source](https://developer.android.com/guide/practices/page-sizes)).

- **Scope.** Only an artifact whose `targetSdkVersion` is 35 or higher is
  checked. Only `lib/arm64-v8a/*.so` and `lib/x86_64/*.so` count, at the
  root of an APK or of any module of an AAB (`<module>/lib/<abi>/*.so`);
  32-bit ABIs, nested directories and assets are ignored. A stored
  library's zip offset is checked in an APK; in an AAB the offset does not
  carry over, so the bundle's own instructions are read instead (next
  item).
- **An AAB's `BundleConfig.pb` decides the zip alignment of the APKs Google
  Play generates.** bundletool stores native libraries uncompressed at the
  alignment it asks for, so a bundle whose ELF segments are all 16 KB
  aligned still yields 4 KB aligned libraries, which fail to install on
  16 KB devices; the fix is AGP 8.5.1 or higher
  ([update packaging](https://developer.android.com/guide/practices/page-sizes#update-packaging)).
  The preflight reads, from bundletool's `config.proto`,
  `BundleConfig.bundletool` (1) `.version` (2) and
  `BundleConfig.optimizations` (2) `.uncompress_native_libraries` (2)
  `.enabled` (1) and `.alignment` (2), and resolves them as bundletool's
  `OptimizationsMerger` does: an unset message falls back to the defaults of
  the bundletool version that built the bundle (uncompressed from 0.6.0), and
  `PAGE_ALIGNMENT_UNSPECIFIED` to 16 KB from 1.17.0 and 4 KB before it, a
  pre-release of 1.17.0 counting as older; an empty version means the
  current bundletool. `PAGE_ALIGNMENT_16K` and `_64K` pass; `_4K` and any
  unknown value give 4 KB, as `ApkSerializerModule` does. A bundle whose
  libraries resolve to uncompressed below 16 KB, with at least one 64-bit
  library, gets one finding under the same code. A `BundleConfig.pb` that
  does not parse, or whose version is not
  `<major>.<minor>.<revision>[-<qualifier>]`, is a `NOTE:`.
- **One finding per library.** Each names the zip path and the ABI under
  `NATIVE_LIB_NOT_16KB_ALIGNED` and goes through the same warn-or-refuse
  setting as the target API level: no second flag.
- **Nothing is read when nothing would be checked.** Native libraries and
  `BundleConfig.pb` are read only when the caller runs a policy and the
  target is 35 or higher; `appstore apk upload`, `customapps create` and
  `expansion-files upload` never read them.
- **The read is a bounded prefix.** The preflight decompresses at most the
  first 8 KiB of each library, charged to the same decompression budget as
  the manifest, and decodes the ELF header and program headers from it with
  `debug/elf`'s types. `elf.NewFile` is not used: it also reads the section
  headers, which sit at the end of the file, so it would need the whole
  library decompressed.
- **A library gplay cannot read is a `NOTE:`, never a finding.** Not ELF, a
  32-bit ELF under a 64-bit ABI, program headers past the prefix, no
  `PT_LOAD` segment, or an exhausted budget: the note names the library and
  says its alignment was not checked. A stored library's zip offset is still
  checked, since it does not depend on the ELF.
- **The check does not wait for the date.** It warns before 1 February 2027,
  which is the point; a CI job that passes `--strict-preflight` refuses such
  an artifact from the day it upgrades gplay.

## Implementation notes

### Order and output

- **The container check runs before the package check**: "you passed an APK
  to a bundle upload" is the more actionable message when both would fail.
- **`--dry-run` names what the preflight found even on a match.** A preview
  that stays silent tells the user nothing about the check it just ran; the
  live path stays silent on success.
- **`appstore apk upload` preflights on the live path only.** Its
  `--dry-run` answers before the file is opened
  ([ADR-0063](./0063-offline-validation-before-the-api.md)), so the
  preflight sits after that branch, still before authentication and before
  the resumable session is reserved, which on an APK of up to 10 GiB is the
  point of running it first.
- **`customapps create` runs the container check only**, accepting a bundle
  or an APK. A custom app is created from the artifact and Google assigns its
  package, so there is no local package to compare against; the mistake left
  to catch is a path that is not an Android package at all, and the same call
  covers the missing or non-regular path.

### Bounds

- **The member cap bounds the classification walk only.** `zip.OpenReader`
  has already read the whole central directory by then; the cap keeps a
  crafted archive of millions of tiny entries from turning classification
  into the slow path the preflight exists to avoid.
- **The per-member cap is sized for a manifest**: a real
  `AndroidManifest.xml` is tens of kilobytes. A member is read to the cap plus
  one byte, so an entry that lies about its uncompressed size is caught by the
  bytes actually read, not by the header.
- **The string pools have their own decode budget.** The member cap bounds
  the manifest's size, not what its pools decode to: every index may alias
  one long entry, each index decodes its own copy, and a document may carry
  many pools. Past the budget the preflight degrades to a note, as for any
  manifest it cannot parse.
- **A length the protobuf manifest, a zip member or a pool index declares is
  compared as `uint64`** before any conversion, so a huge value cannot wrap
  into a plausible `int`. The binary-XML reader converts first and relies on
  its `< 0` and `<= 0` guards instead, which must stay. An index
  array whose declared count cannot fit in the chunk is refused before it
  drives an allocation, and a chunk size of zero, negative or past the
  document stops the walk.

### Reading the formats

- **The AAB markers are checked before the APK ones.** An AAB has no root
  `AndroidManifest.xml`, so the two cannot both match; the AAB pair is the
  more specific test.
- **A duplicated member name resolves to its first occurrence**, the
  classic spoofing defence.
- **Both string-pool encodings are read**: aapt2 writes modified UTF-8,
  older aapt wrote UTF-16LE, and both occur in the wild.
- **The `package` attribute carries no namespace**, in both encodings; an
  `android:`-prefixed attribute named `package` is a different attribute.
- **The aapt2 protobuf manifest is read by field number** from three
  messages of `Resources.proto`: `XmlNode` (`element` = 1), `XmlElement`
  (`name` = 3, `attribute` = 4) and `XmlAttribute` (`namespace_uri` = 1,
  `name` = 2, `value` = 3). The deprecated group wire types (3 and 4) never
  appear in aapt2 output and are refused.
- **A partial answer is still an answer.** A truncated binary-XML tail is
  clamped to the bytes present, since `<manifest>` sits near the front; a bad
  string offset costs that one string, not the pool, since only `manifest` and
  `package` must resolve.

### Fixtures

- **Fixtures store empty members and deflate the rest.** A Deflate writer per
  member made the 65k-member cap fixtures the slowest tests in the suite,
  while members with content stay deflated so the decompression limits are
  still exercised. Production code does not import `internal/artifacttest`.
