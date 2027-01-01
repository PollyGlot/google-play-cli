# Changelog

All notable changes to `gplay` are documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and the project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [2.10.0](https://github.com/PollyGlot/google-play-cli/compare/v2.9.1...v2.10.0) (2027-01-01)


### Features

* **releases:** bound the age of the vitals a healthy verdict rests on ([#1099](https://github.com/PollyGlot/google-play-cli/issues/1099)) ([6d86200](https://github.com/PollyGlot/google-play-cli/commit/6d86200e2194b53229db6dfb0aae7b343348eaf5))
* **releases:** hold the gate until the vitals are later than the last step ([#1100](https://github.com/PollyGlot/google-play-cli/issues/1100)) ([a18d076](https://github.com/PollyGlot/google-play-cli/commit/a18d0767bdf2b6bbbe4e1641532026b71ed3e232))
* **releases:** pick the only release a rollout verb can act on ([#1096](https://github.com/PollyGlot/google-play-cli/issues/1096)) ([284a943](https://github.com/PollyGlot/google-play-cli/commit/284a943fba4a2fe2496f1f15f7af253021046441))
* **releases:** preview an upload against the live track with upload --plan ([#1098](https://github.com/PollyGlot/google-play-cli/issues/1098)) ([6238a6b](https://github.com/PollyGlot/google-play-cli/commit/6238a6bd43c43eec384da6f0ef6f226dd509db6c))
* **releases:** say what an upload or a promotion supersedes, and what keeps serving ([#1097](https://github.com/PollyGlot/google-play-cli/issues/1097)) ([5f887d6](https://github.com/PollyGlot/google-play-cli/commit/5f887d6d1ac541bea8b5896dfe61aa9d23f89266))

## [2.9.1](https://github.com/PollyGlot/google-play-cli/compare/v2.9.0...v2.9.1) (2026-12-22)


### Bug Fixes

* **api:** stop announcing a write that may have landed as retryable ([#1076](https://github.com/PollyGlot/google-play-cli/issues/1076)) ([902eb32](https://github.com/PollyGlot/google-play-cli/commit/902eb32f10b81b1d02a1f7f3318a5da5b2fc08af))
* **auth:** keep the OS keychain when several gplay processes start together ([#1062](https://github.com/PollyGlot/google-play-cli/issues/1062)) ([037faf4](https://github.com/PollyGlot/google-play-cli/commit/037faf4daafa948fc710082a03a279b3a179adde))
* **auth:** make doctor honour --timeout and --retry, and stop blaming the key for a network failure ([#1075](https://github.com/PollyGlot/google-play-cli/issues/1075)) ([9b8122d](https://github.com/PollyGlot/google-play-cli/commit/9b8122d8a9f4ff26cd05449c743ced0434dcc57a))
* **auth:** refuse a damaged private key before any request, exit 10 instead of 50 ([#1063](https://github.com/PollyGlot/google-play-cli/issues/1063)) ([a47b0b8](https://github.com/PollyGlot/google-play-cli/commit/a47b0b8388ed39e51cfd492dc343cbc1aaf5df91))
* **auth:** send a 403 to Users and permissions, where Google now grants access ([#1079](https://github.com/PollyGlot/google-play-cli/issues/1079)) ([af9303a](https://github.com/PollyGlot/google-play-cli/commit/af9303a0cfd5679f07a4727b0564d8d1e197f3bf))
* **build:** build on Go 1.27.5 to clear four stdlib vulnerabilities flagged by govulncheck ([#1027](https://github.com/PollyGlot/google-play-cli/issues/1027)) ([ca082fd](https://github.com/PollyGlot/google-play-cli/commit/ca082fd9fe89b233728f013df5d22c980e16ce31))
* **build:** install the latest 2.x with go install ([#1080](https://github.com/PollyGlot/google-play-cli/issues/1080)) ([581dfd4](https://github.com/PollyGlot/google-play-cli/commit/581dfd4a4f254b773bf2110954fb238aca7e7cab))
* **iap:** require --confirm before iap apply removes a purchase option ([#1067](https://github.com/PollyGlot/google-play-cli/issues/1067)) ([30045a0](https://github.com/PollyGlot/google-play-cli/commit/30045a05dd2648e69e008d28d85d8e32173c4d79))
* **metadata:** accept the 86 locales Google Play lists and warn on eight others ([#1069](https://github.com/PollyGlot/google-play-cli/issues/1069)) ([37d5d1b](https://github.com/PollyGlot/google-play-cli/commit/37d5d1b1162ea3c02d127d9a9271e6975d03af1c))
* **metadata:** report a gallery whose order differs instead of calling it unchanged ([#1068](https://github.com/PollyGlot/google-play-cli/issues/1068)) ([6cb29d6](https://github.com/PollyGlot/google-play-cli/commit/6cb29d6ea8ce319832819d4eab71cfbca9fa4a7e))
* **platform:** say when a check looked at nothing and refuse a missing body ([#1073](https://github.com/PollyGlot/google-play-cli/issues/1073)) ([437dccc](https://github.com/PollyGlot/google-play-cli/commit/437dccc1ef53b2ed9343f530ca5c8df6192107d0))
* **releases:** check every local input before an upload opens an Edit ([#1070](https://github.com/PollyGlot/google-play-cli/issues/1070)) ([3d8d2c2](https://github.com/PollyGlot/google-play-cli/commit/3d8d2c23296d1fabbeded00679df7887e24e7402))
* **releases:** report an already used versionCode as VERSION_CODE_ALREADY_USED, exit 60 instead of 11 ([#1061](https://github.com/PollyGlot/google-play-cli/issues/1061)) ([9347917](https://github.com/PollyGlot/google-play-cli/commit/9347917337294d87eed24e0ac5a866ebebfdac29))
* **releases:** report the degraded verdict when the gate cannot halt the release ([#1066](https://github.com/PollyGlot/google-play-cli/issues/1066)) ([6c61104](https://github.com/PollyGlot/google-play-cli/commit/6c61104cca32ff3075f6b12762176d880115dc91))
* **releases:** resume an upload after a 429 or 408, and name an expired upload session ([#1071](https://github.com/PollyGlot/google-play-cli/issues/1071)) ([034a258](https://github.com/PollyGlot/google-play-cli/commit/034a258f2628281fb8dcb80b489a488faaf4ded2))
* **reviews:** refuse a --batch file whose reply opens with an unclosed quote ([#1065](https://github.com/PollyGlot/google-play-cli/issues/1065)) ([ef0d795](https://github.com/PollyGlot/google-play-cli/commit/ef0d79500df2245bb6fbf64aacaf1947c235aaba))
* **subscriptions:** apply a changed startTime or endTime of an offer ([#1074](https://github.com/PollyGlot/google-play-cli/issues/1074)) ([839ae75](https://github.com/PollyGlot/google-play-cli/commit/839ae758edf5782e9e5816842507832e9fa66289))
* **subscriptions:** show exact amounts in the prices convert table ([#1072](https://github.com/PollyGlot/google-play-cli/issues/1072)) ([abf39de](https://github.com/PollyGlot/google-play-cli/commit/abf39dec965396cd0a8ebb5b2aa9f394a36c8c45))
* **team:** show when Google returned only part of a user's permissions ([#1064](https://github.com/PollyGlot/google-play-cli/issues/1064)) ([04feef7](https://github.com/PollyGlot/google-play-cli/commit/04feef7647801cd7bfe5458f015838e86a14eee0))

## [2.9.0](https://github.com/PollyGlot/google-play-cli/compare/v2.8.0...v2.9.0) (2026-12-09)


### Features

* **releases:** advance, hold or halt a staged rollout from its vitals verdict ([#1002](https://github.com/PollyGlot/google-play-cli/issues/1002)) ([8ea820e](https://github.com/PollyGlot/google-play-cli/commit/8ea820e6b6e386dfb7e30effe48b2ac684c56b20))
* **vitals:** judge the release in rollout from its crash and ANR rates ([#998](https://github.com/PollyGlot/google-play-cli/issues/998)) ([35f0464](https://github.com/PollyGlot/google-play-cli/commit/35f046490342bada1745bac37d8b1108674ebc6f))


### Bug Fixes

* **releases:** treat form-factor production tracks like production ([#1007](https://github.com/PollyGlot/google-play-cli/issues/1007)) ([ed0720b](https://github.com/PollyGlot/google-play-cli/commit/ed0720b459c03a9f581ecdde4ba6600864b16ac9))
* stop trusting --dest, device tier bodies and --kms-key before checking them ([#1008](https://github.com/PollyGlot/google-play-cli/issues/1008)) ([cc16a7c](https://github.com/PollyGlot/google-play-cli/commit/cc16a7c87c423b7b361392f4fabf08a80d63207c))

## [2.8.0](https://github.com/PollyGlot/google-play-cli/compare/v2.7.0...v2.8.0) (2026-12-06)


### Features

* **releases:** add version-code next to print the next free versionCode ([#994](https://github.com/PollyGlot/google-play-cli/issues/994)) ([52a141a](https://github.com/PollyGlot/google-play-cli/commit/52a141a5b3cc86606435ec59bae569017d2c6970))
* **releases:** flag native libraries not aligned for 16 KB memory pages ([#995](https://github.com/PollyGlot/google-play-cli/issues/995)) ([dd9cf74](https://github.com/PollyGlot/google-play-cli/commit/dd9cf74a0ea40ebcfa1cb2446d54867ebe247837))
* **releases:** warn or refuse an upload whose targetSdkVersion is below Play's requirement ([#993](https://github.com/PollyGlot/google-play-cli/issues/993)) ([22c479b](https://github.com/PollyGlot/google-play-cli/commit/22c479b10b37abc5421e90b133b32a2b47e29053))


### Bug Fixes

* **exit:** tell a disabled Play Developer API apart from a missing grant ([#992](https://github.com/PollyGlot/google-play-cli/issues/992)) ([8e7457b](https://github.com/PollyGlot/google-play-cli/commit/8e7457b0d2d45df9da85e147a91243489cb42c2a))

## [2.7.0](https://github.com/PollyGlot/google-play-cli/compare/v2.6.2...v2.7.0) (2026-12-02)


### Features

* **releases:** list review and publication lifecycle states ([#965](https://github.com/PollyGlot/google-play-cli/issues/965)) ([20af9de](https://github.com/PollyGlot/google-play-cli/commit/20af9deb4cff0b861e8210099f4a69b61183ee11))


### Bug Fixes

* a --batch read failure no longer hangs, and an image write replaces every case variant ([#961](https://github.com/PollyGlot/google-play-cli/issues/961)) ([aec51e5](https://github.com/PollyGlot/google-play-cli/commit/aec51e570f714ab20a40c20cd5a76e0a5c17a800))

## [2.6.2](https://github.com/PollyGlot/google-play-cli/compare/v2.6.1...v2.6.2) (2026-11-27)


### Bug Fixes

* **releases:** an invalid --release-notes-dir exits 2 before auth, like the other release flag rules ([#938](https://github.com/PollyGlot/google-play-cli/issues/938)) ([a707f93](https://github.com/PollyGlot/google-play-cli/commit/a707f93718dc4c46578b25f5fd18c3f8f70237ac))
* **vitals:** preset help names the metric it prints and how to query the others ([#935](https://github.com/PollyGlot/google-play-cli/issues/935)) ([5ad33ee](https://github.com/PollyGlot/google-play-cli/commit/5ad33ee0c3621188339c7127882e555450ce171b))
* **vitals:** slowstart and errors counts send the dimension the API requires ([#939](https://github.com/PollyGlot/google-play-cli/issues/939)) ([46887fd](https://github.com/PollyGlot/google-play-cli/commit/46887fd9bece4a712729589b2b294063ae003ec6))

## [2.6.1](https://github.com/PollyGlot/google-play-cli/compare/v2.6.0...v2.6.1) (2026-11-26)


### Bug Fixes

* **api:** an undecodable 2xx body exits 30, a request never sent exits 20 or 1 ([#918](https://github.com/PollyGlot/google-play-cli/issues/918)) ([a2a28be](https://github.com/PollyGlot/google-play-cli/commit/a2a28be55432e7cc311a12c197de1cf209dfc572))
* **api:** re-decoded listing items and tracks exit 30 on a malformed 2xx ([#927](https://github.com/PollyGlot/google-play-cli/issues/927)) ([d01d3a8](https://github.com/PollyGlot/google-play-cli/commit/d01d3a8423338a26e9a3134ce2990646f4bd024e))
* **api:** second-pass decoders exit 30, module-built requests never sent exit 1 ([#923](https://github.com/PollyGlot/google-play-cli/issues/923)) ([3636b85](https://github.com/PollyGlot/google-play-cli/commit/3636b8568346d9a71699654fef17d41ded43e6b7))
* **output:** an empty 2xx body fails at decode instead of falling back in the JSON renderers ([#921](https://github.com/PollyGlot/google-play-cli/issues/921)) ([9d7f6da](https://github.com/PollyGlot/google-play-cli/commit/9d7f6da08d43566f7fadee601929d4a44efd3016))
* **transport:** stream the scope capture and send an unreplayable body once ([#922](https://github.com/PollyGlot/google-play-cli/issues/922)) ([04e0bef](https://github.com/PollyGlot/google-play-cli/commit/04e0bef70a78bae09660ffadc19287af1aaf226c))

## [2.6.0](https://github.com/PollyGlot/google-play-cli/compare/v2.5.1...v2.6.0) (2026-11-25)


### Features

* **releases:** carry the requires array in upload --dry-run JSON ([#907](https://github.com/PollyGlot/google-play-cli/issues/907)) ([464cbd3](https://github.com/PollyGlot/google-play-cli/commit/464cbd351e4613bf6461b786094eec0967bafe10))


### Bug Fixes

* **apps:** report a failed batch save as a failure for every accepted package ([#912](https://github.com/PollyGlot/google-play-cli/issues/912)) ([d93c7f8](https://github.com/PollyGlot/google-play-cli/commit/d93c7f88f8ff2c0974e828d302b0cbb5bf6e58f9))
* **appstore:** say that submit returns the updateId of the submitted version ([#913](https://github.com/PollyGlot/google-play-cli/issues/913)) ([ed9e992](https://github.com/PollyGlot/google-play-cli/commit/ed9e9921d14972c9a816820fd0be7da19b3e67a4))
* **config:** fail closed when the write root does not resolve ([#909](https://github.com/PollyGlot/google-play-cli/issues/909)) ([0fece0b](https://github.com/PollyGlot/google-play-cli/commit/0fece0b6d79085a7592f0c8a2d713d9359ad26b2))
* **monetization:** keep the empty-catalog pull guard when a local file is malformed ([#911](https://github.com/PollyGlot/google-play-cli/issues/911)) ([c3f912f](https://github.com/PollyGlot/google-play-cli/commit/c3f912f31a147acee3bbfacd8c3aaf1be70be794))
* **output:** print an acknowledgement on every empty write response ([#914](https://github.com/PollyGlot/google-play-cli/issues/914)) ([3f2ee55](https://github.com/PollyGlot/google-play-cli/commit/3f2ee55386b5c9e3522291ee655331923bfa5672))
* **releases:** exit 2 on an ambiguous sharing artifact, like releases upload ([#908](https://github.com/PollyGlot/google-play-cli/issues/908)) ([9573e3d](https://github.com/PollyGlot/google-play-cli/commit/9573e3d95ea0f160ea058c18b6ebbdd933734525))
* **releases:** refuse a dropped release-note locale in promote --plan as the live run does ([#905](https://github.com/PollyGlot/google-play-cli/issues/905)) ([f4e13e0](https://github.com/PollyGlot/google-play-cli/commit/f4e13e0f5635555d3fd7c3262cc04f3ca99f238f))
* **reviews:** refuse a truncated reviews history export like gplay reports does ([#906](https://github.com/PollyGlot/google-play-cli/issues/906)) ([d44d348](https://github.com/PollyGlot/google-play-cli/commit/d44d3485396ded5de21034b30854c8aae629921f))
* **subscriptions:** name the product, base plan or offer on an addressed 404 ([#910](https://github.com/PollyGlot/google-play-cli/issues/910)) ([0e56e14](https://github.com/PollyGlot/google-play-cli/commit/0e56e14a834ef5d53bee93f64f9511f3e6964660))

## [2.5.1](https://github.com/PollyGlot/google-play-cli/compare/v2.5.0...v2.5.1) (2026-11-23)


### Bug Fixes

* **api:** finalize a fully acknowledged resumable upload with the probe, not an empty chunk ([#889](https://github.com/PollyGlot/google-play-cli/issues/889)) ([f07e51e](https://github.com/PollyGlot/google-play-cli/commit/f07e51e2b4afecab257fe845e8337cf5de813c4f))
* **metadata:** follow or refuse a symlinked locale directory instead of skipping it, so --prune keeps its Listing ([#892](https://github.com/PollyGlot/google-play-cli/issues/892)) ([e383695](https://github.com/PollyGlot/google-play-cli/commit/e383695af32c6ae9ce3f054c4cb493feba8adcd2))
* **monetization:** refuse a malformed catalog file as a usage error before auth ([#901](https://github.com/PollyGlot/google-play-cli/issues/901)) ([1b69b85](https://github.com/PollyGlot/google-play-cli/commit/1b69b858f29039d1a2dd21215d740252458ca96d))
* **pathguard:** exit 2 on an escaping symlink from tree commands, not 20 ([#902](https://github.com/PollyGlot/google-play-cli/issues/902)) ([036f669](https://github.com/PollyGlot/google-play-cli/commit/036f669b095ded16a2da7708bc9da76544b5a269))
* **schema:** stop the help from restricting the Schema index to the Android Publisher API ([#899](https://github.com/PollyGlot/google-play-cli/issues/899)) ([7b31ea7](https://github.com/PollyGlot/google-play-cli/commit/7b31ea73ddd284a069963a460b5adf483a56bbc1))
* **team:** refuse a blank --role or --permissions instead of emptying the permission set ([#890](https://github.com/PollyGlot/google-play-cli/issues/890)) ([268d0ab](https://github.com/PollyGlot/google-play-cli/commit/268d0aba297ffa9adbe09f15a7983f20514409e3))

## [2.5.0](https://github.com/PollyGlot/google-play-cli/compare/v2.4.2...v2.5.0) (2026-11-16)


### Features

* **releases:** promote reads its destination and gains --plan ([#835](https://github.com/PollyGlot/google-play-cli/issues/835)) ([56427c6](https://github.com/PollyGlot/google-play-cli/commit/56427c64778a26fa11976d8297fd4f0fb69bab93))
* send latencyTolerance, aiGeneratedState, userCohort, sampleErrorReportLimit and versionRange ([#834](https://github.com/PollyGlot/google-play-cli/issues/834)) ([847da42](https://github.com/PollyGlot/google-play-cli/commit/847da425433c58ea228b25800f583243445cd9be))


### Bug Fixes

* **auth:** tell a network failure from a refused key in auth doctor ([#820](https://github.com/PollyGlot/google-play-cli/issues/820)) ([13a86e8](https://github.com/PollyGlot/google-play-cli/commit/13a86e8bb122fa83db168b5c130097e5020ea5a1))
* **auth:** tighten loose keystore paths on write, keep GPLAY_ variables out of git ([#817](https://github.com/PollyGlot/google-play-cli/issues/817)) ([8123fe0](https://github.com/PollyGlot/google-play-cli/commit/8123fe02e3373111897178e8df74463e7eeedafb))
* **build:** build on Go 1.27.4 to pick up the net/http fix ([#815](https://github.com/PollyGlot/google-play-cli/issues/815)) ([54dedc0](https://github.com/PollyGlot/google-play-cli/commit/54dedc071bd35cd2581fd7532e5badfbc9a916f3))
* **config:** refuse init through symlinks and pin the tracked check to the repo ([#799](https://github.com/PollyGlot/google-play-cli/issues/799)) ([4127604](https://github.com/PollyGlot/google-play-cli/commit/4127604309916d301bc71e3a15bbae7890c63264))
* **metadata:** fetch pulled images without the OAuth token, over https only ([#803](https://github.com/PollyGlot/google-play-cli/issues/803)) ([4b4c672](https://github.com/PollyGlot/google-play-cli/commit/4b4c672e3a788a0a7f4705e79276973b1ee5b5ae))
* **metadata:** read one store image at a time in images apply and validate ([#824](https://github.com/PollyGlot/google-play-cli/issues/824)) ([32f4223](https://github.com/PollyGlot/google-play-cli/commit/32f4223d763873af43a755ff57010d6b024bc6f7))
* **monetization:** diagnose a refused offer delete, list catalogs 20 per page ([#822](https://github.com/PollyGlot/google-play-cli/issues/822)) ([3dbec84](https://github.com/PollyGlot/google-play-cli/commit/3dbec8421c52bed21fc52e0882977c626cc3b63f))
* **monetization:** refuse dropping an ACTIVE base plan at plan time, with a hint that converges ([#806](https://github.com/PollyGlot/google-play-cli/issues/806)) ([57158df](https://github.com/PollyGlot/google-play-cli/commit/57158dfb6b4ffb913c0f6456e1dfc4002a0b95e6))
* **monetization:** split iap apply batch writes at the 100 requests Discovery allows ([#821](https://github.com/PollyGlot/google-play-cli/issues/821)) ([e852d66](https://github.com/PollyGlot/google-play-cli/commit/e852d664544ba77ee77067a6ec8fdb33f99fed74))
* **output:** sanitize every human view at the render boundary ([#804](https://github.com/PollyGlot/google-play-cli/issues/804)) ([825853a](https://github.com/PollyGlot/google-play-cli/commit/825853a58dcb5813d2d17e1c2a53b7080237b184))
* **releases:** drop countryTargeting from a completed release ([#801](https://github.com/PollyGlot/google-play-cli/issues/801)) ([e1b5a29](https://github.com/PollyGlot/google-play-cli/commit/e1b5a29b3f115fa4c9a6c9a8c000f432f687e73c))
* **releases:** let edits discard clear an unreadable pin, check release notes before upload ([#823](https://github.com/PollyGlot/google-play-cli/issues/823)) ([8606437](https://github.com/PollyGlot/google-play-cli/commit/86064375d80cbbdd04ba7835a328cbbd4fa0c742))
* **reports:** bound report downloads by inactivity, not the 60s total ([#802](https://github.com/PollyGlot/google-play-cli/issues/802)) ([eafb36a](https://github.com/PollyGlot/google-play-cli/commit/eafb36ad14bc3c0646060155876dd9bd64df2d29))
* **reviews:** ask for 100 reviews per page, warn on a reply over 350 characters ([#816](https://github.com/PollyGlot/google-play-cli/issues/816)) ([29400bc](https://github.com/PollyGlot/google-play-cli/commit/29400bc4cb01932229c873aa1e5fbbcb04106c11))
* **testers:** print the planned body on set --dry-run --output json ([#798](https://github.com/PollyGlot/google-play-cli/issues/798)) ([3c037ef](https://github.com/PollyGlot/google-play-cli/commit/3c037ef0ec0549f3c06bbbe307ef32138fec9cd9))
* **tracks:** prefix form factor track names on create ([#796](https://github.com/PollyGlot/google-play-cli/issues/796)) ([3178741](https://github.com/PollyGlot/google-play-cli/commit/317874110522f39717c1cb58b615dbcdf82fa444))
* **vitals:** list only the periods each command accepts in --period help ([#819](https://github.com/PollyGlot/google-play-cli/issues/819)) ([533383c](https://github.com/PollyGlot/google-play-cli/commit/533383cc41a0ba823921aefe504bb28abacbd523))
* **vitals:** send the hours of an hour window to errors issues and reports ([#797](https://github.com/PollyGlot/google-play-cli/issues/797)) ([16e1037](https://github.com/PollyGlot/google-play-cli/commit/16e10375bb245935e26ae6aefeaed5ab8324a5f4))

## [2.4.2](https://github.com/PollyGlot/google-play-cli/compare/v2.4.1...v2.4.2) (2026-11-13)


### Bug Fixes

* **install-skills:** pin the skills for 2.4.1 ([#765](https://github.com/PollyGlot/google-play-cli/issues/765)) ([1f4a2d8](https://github.com/PollyGlot/google-play-cli/commit/1f4a2d86b5362ba8bf710bb3220aa4e138568012))
* **install-skills:** stop cutting a release for a skills repin ([#767](https://github.com/PollyGlot/google-play-cli/issues/767)) ([97bd9cd](https://github.com/PollyGlot/google-play-cli/commit/97bd9cd8e26200b1998d337045bb80b6af7b8a40))
* **metadata:** pull original-size images, not 512px thumbnails ([#772](https://github.com/PollyGlot/google-play-cli/issues/772)) ([a18ab95](https://github.com/PollyGlot/google-play-cli/commit/a18ab95d1d8e0ef32af5bb0c4dca938a3ee7523d))
* **metadata:** stage pulled images on disk, not in memory ([#773](https://github.com/PollyGlot/google-play-cli/issues/773)) ([5b2d361](https://github.com/PollyGlot/google-play-cli/commit/5b2d361929af2800f0c79221790f4b3878b95958))
* **vitals:** end the query window at the metric set freshness ([#771](https://github.com/PollyGlot/google-play-cli/issues/771)) ([dc5f304](https://github.com/PollyGlot/google-play-cli/commit/dc5f304656b4d05247aab0d111e3ecdc77e0d9af))

## [2.4.1](https://github.com/PollyGlot/google-play-cli/compare/v2.4.0...v2.4.1) (2026-11-10)


### Bug Fixes

* **iap:** stop advising activation of a migrated INACTIVE_PUBLISHED option ([#763](https://github.com/PollyGlot/google-play-cli/issues/763)) ([f90e06a](https://github.com/PollyGlot/google-play-cli/commit/f90e06a4c52b16721a4b0c3ee78a23a3965f6f5b))
* **install-skills:** pin the skills for 2.4.0 and ship gplay-reports ([#756](https://github.com/PollyGlot/google-play-cli/issues/756)) ([03d416e](https://github.com/PollyGlot/google-play-cli/commit/03d416e8ce536ac78b425a057339b02e010698e9))
* **metadata:** stop requesting the removed promoGraphic image slot ([#758](https://github.com/PollyGlot/google-play-cli/issues/758)) ([f7bd127](https://github.com/PollyGlot/google-play-cli/commit/f7bd1271713a2383dfb9e667a595536c22a07eb5))

## [2.4.0](https://github.com/PollyGlot/google-play-cli/compare/v2.3.3...v2.4.0) (2026-11-09)


### Features

* **releases:** cover system APK variants, the last parked Android Publisher methods ([#750](https://github.com/PollyGlot/google-play-cli/issues/750)) ([c6b2d34](https://github.com/PollyGlot/google-play-cli/commit/c6b2d348622c2ab060ed635be8986596edeee061))
* **releases:** preview a transition from the live track with --plan ([#754](https://github.com/PollyGlot/google-play-cli/issues/754)) ([f79dea8](https://github.com/PollyGlot/google-play-cli/commit/f79dea838cfeaa64c7ce5b0971dc2be14c508168))


### Bug Fixes

* **iap:** pull and apply read v2 only when Google retired the legacy API ([#748](https://github.com/PollyGlot/google-play-cli/issues/748)) ([70cd0e3](https://github.com/PollyGlot/google-play-cli/commit/70cd0e30467c76cfbfab215513bace7c64e10c4c))
* **releases:** let --plan run under GPLAY_READONLY like --dry-run ([#755](https://github.com/PollyGlot/google-play-cli/issues/755)) ([1de99c4](https://github.com/PollyGlot/google-play-cli/commit/1de99c434c31506498bdd3d09536f954bbfde082))

## [2.3.3](https://github.com/PollyGlot/google-play-cli/compare/v2.3.2...v2.3.3) (2026-11-02)


### Bug Fixes

* **build:** build on Go 1.27.3 to pick up the crypto/x509 fix ([#724](https://github.com/PollyGlot/google-play-cli/issues/724)) ([779a1a2](https://github.com/PollyGlot/google-play-cli/commit/779a1a2945e11e9da045e88898a4d0d510c7f7a4))
* **releases:** drop userFraction from completed releases ([#732](https://github.com/PollyGlot/google-play-cli/issues/732)) ([982fe57](https://github.com/PollyGlot/google-play-cli/commit/982fe57b9bc99c3d9b8555e8fcba580bd257d60d))
* **releases:** let releases complete supersede the previous completed release ([#739](https://github.com/PollyGlot/google-play-cli/issues/739)) ([f01b030](https://github.com/PollyGlot/google-play-cli/commit/f01b0307b1ecf7ba51b415b6521ba4e2aaa4859a))
* **releases:** refuse --staged 1.0 and type the release status with its fraction ([#738](https://github.com/PollyGlot/google-play-cli/issues/738)) ([784b27d](https://github.com/PollyGlot/google-play-cli/commit/784b27d41427bb3cec8969e4995bd09ad8ed3d4e))

## [2.3.2](https://github.com/PollyGlot/google-play-cli/compare/v2.3.1...v2.3.2) (2026-10-22)


### Bug Fixes

* **artifact:** cap the bytes an APK string pool decodes ([#717](https://github.com/PollyGlot/google-play-cli/issues/717)) ([d7ed649](https://github.com/PollyGlot/google-play-cli/commit/d7ed6494e1b25058f011d1d970953606907e66d1))
* **config:** ignore a .gplay/ another user owns, contain the default catalog dir ([#718](https://github.com/PollyGlot/google-play-cli/issues/718)) ([5e003d3](https://github.com/PollyGlot/google-play-cli/commit/5e003d35eb25c11c991645134e69d09b69eb6c0c))

## [2.3.1](https://github.com/PollyGlot/google-play-cli/compare/v2.3.0...v2.3.1) (2026-10-16)


### Bug Fixes

* **build:** build on Go 1.27.2 to pick up the stdlib security fixes ([#707](https://github.com/PollyGlot/google-play-cli/issues/707)) ([f4c60e7](https://github.com/PollyGlot/google-play-cli/commit/f4c60e7707ddca16f2a198e67b9cdf2340b27fab))

## [2.3.0](https://github.com/PollyGlot/google-play-cli/compare/v2.2.0...v2.3.0) (2026-10-12)


### Features

* --if-exists skip|update|fail on tracks create and team users add ([#700](https://github.com/PollyGlot/google-play-cli/issues/700)) ([e74e52c](https://github.com/PollyGlot/google-play-cli/commit/e74e52c6b2be4d9c544d8b72e380de90864d6c8f))
* removed verbs and flags name their replacement ([#703](https://github.com/PollyGlot/google-play-cli/issues/703)) ([98893a6](https://github.com/PollyGlot/google-play-cli/commit/98893a67a67e62a4e99b8290f97ceadd8a16075c))
* **reports:** read Bulk reports (statistics and finances) from the Reporting bucket ([#699](https://github.com/PollyGlot/google-play-cli/issues/699)) ([df204c6](https://github.com/PollyGlot/google-play-cli/commit/df204c6f81661f85388adad82fb980635777fbf9))

## [2.2.0](https://github.com/PollyGlot/google-play-cli/compare/v2.1.0...v2.2.0) (2026-10-11)


### Features

* **releases:** register externally hosted APKs on releases upload ([#684](https://github.com/PollyGlot/google-play-cli/issues/684)) ([4a3ac69](https://github.com/PollyGlot/google-play-cli/commit/4a3ac69c8c89668fcd1459023b647b0aceb5319d))
* **releases:** ship several artifacts and retained versionCodes in one upload ([#683](https://github.com/PollyGlot/google-play-cli/issues/683)) ([ec7ed46](https://github.com/PollyGlot/google-play-cli/commit/ec7ed46aea6d9d44098c64b8674421b242d9b962))
* **schema:** look the API surface up by gplay command with --command ([#680](https://github.com/PollyGlot/google-play-cli/issues/680)) ([0fc1837](https://github.com/PollyGlot/google-play-cli/commit/0fc183777f9932bc749b41e39cb96e0258daf967))

## [2.1.0](https://github.com/PollyGlot/google-play-cli/compare/v2.0.0...v2.1.0) (2026-10-06)


### Features

* **orders:** add orders voided list, the voided-purchases reconciliation feed ([#667](https://github.com/PollyGlot/google-play-cli/issues/667)) ([2ed53ca](https://github.com/PollyGlot/google-play-cli/commit/2ed53ca869e678408dd8f544b2826e6d74879689))
* **releases:** --release-name on releases upload ([#672](https://github.com/PollyGlot/google-play-cli/issues/672)) ([38d57bd](https://github.com/PollyGlot/google-play-cli/commit/38d57bd812b810f2ed702dc6136891e13026128e))
* **releases:** --update-priority on upload and promote, carried over on promote ([#670](https://github.com/PollyGlot/google-play-cli/issues/670)) ([40f2ce9](https://github.com/PollyGlot/google-play-cli/commit/40f2ce9c919989432a47278e262ec049763c7807))
* **tracks:** --form-factor on tracks create (WEAR / AUTOMOTIVE closed tracks) ([#669](https://github.com/PollyGlot/google-play-cli/issues/669)) ([cb9ee22](https://github.com/PollyGlot/google-play-cli/commit/cb9ee22437753cafecd225a9e48ae9e340483bca))
* **vitals:** add vitals releases and complete --version-code from it ([#671](https://github.com/PollyGlot/google-play-cli/issues/671)) ([1a84853](https://github.com/PollyGlot/google-play-cli/commit/1a848534eef97ba962a132ef7d8f9fb662f18db8))

## [2.0.0](https://github.com/PollyGlot/google-play-cli/compare/v1.7.1...v2.0.0) (2026-09-28)


### ⚠ BREAKING CHANGES

* **output:** resource field in the error envelope, package means package ([#638](https://github.com/PollyGlot/google-play-cli/issues/638))
* **cli:** one canonical name per flag and verb ([#639](https://github.com/PollyGlot/google-play-cli/issues/639))

### Features

* **cli:** one canonical name per flag and verb ([#639](https://github.com/PollyGlot/google-play-cli/issues/639)) ([6e7d90e](https://github.com/PollyGlot/google-play-cli/commit/6e7d90ea21f485631c87a8a2ed204e3299242358))
* **output:** resource field in the error envelope, package means package ([#638](https://github.com/PollyGlot/google-play-cli/issues/638)) ([c22798a](https://github.com/PollyGlot/google-play-cli/commit/c22798a801b7f4bebec96c8a8a9ee8b328497c3b))


### Bug Fixes

* **install-skills:** pin the skills commit that speaks the 2.0 flag and verb names ([#651](https://github.com/PollyGlot/google-play-cli/issues/651)) ([2751553](https://github.com/PollyGlot/google-play-cli/commit/275155318618466445447b8b05fc6d39d3c0b92c))

## [1.7.1](https://github.com/PollyGlot/google-play-cli/compare/v1.7.0...v1.7.1) (2026-09-28)


### Bug Fixes

* move the remaining modules onto the executor, one paginator, listings that say where the next page is ([#643](https://github.com/PollyGlot/google-play-cli/issues/643)) ([6d3d6a7](https://github.com/PollyGlot/google-play-cli/commit/6d3d6a7940ea4fa8cc60e97acf1ae4f199873b81))
* **play:** Edit-scoped modules on the api executor and the test kit ([#641](https://github.com/PollyGlot/google-play-cli/issues/641)) ([0cf6e0a](https://github.com/PollyGlot/google-play-cli/commit/0cf6e0aedc6448829d44a21ff95d2ad918a7a6a4))


### Performance Improvements

* **auth:** drop golang.org/x/oauth2/google and the GCE metadata client ([#647](https://github.com/PollyGlot/google-play-cli/issues/647)) ([dcc5f27](https://github.com/PollyGlot/google-play-cli/commit/dcc5f27ea5feebb1a45b10d1e650c720b546291c))

## [1.7.0](https://github.com/PollyGlot/google-play-cli/compare/v1.6.2...v1.7.0) (2026-09-26)


### Features

* **edits:** opt-in review behavior on commit, unknown commit outcome, API 401 ([#623](https://github.com/PollyGlot/google-play-cli/issues/623)) ([aa86db2](https://github.com/PollyGlot/google-play-cli/commit/aa86db2a56285a03e104a4af2851c7e0e7bfdb88))
* **releases:** add --device-tier-config; refuse path-like Account names; route questions to Issues ([#631](https://github.com/PollyGlot/google-play-cli/issues/631)) ([39fc3e1](https://github.com/PollyGlot/google-play-cli/commit/39fc3e1839e8098487af3078df3efc21fdb9c7e3))


### Bug Fixes

* **auth:** honest credential storage and stricter input checks ([#617](https://github.com/PollyGlot/google-play-cli/issues/617)) ([aebfb7b](https://github.com/PollyGlot/google-play-cli/commit/aebfb7b4a23da9e9a301cb421517733c42533b87))
* **cli:** JSON envelope for CLI misuse, named fixes, strict positional args ([#637](https://github.com/PollyGlot/google-play-cli/issues/637)) ([26511a4](https://github.com/PollyGlot/google-play-cli/commit/26511a4e12e37c14cf673dfb94e8fdec4131be3c))
* **commands:** one package resolver, one usage-error type, one Edit error classifier ([#620](https://github.com/PollyGlot/google-play-cli/issues/620)) ([b9990bd](https://github.com/PollyGlot/google-play-cli/commit/b9990bd49b35ab75010c31a7062097156cd3fd99))
* **exit:** repair the exit-codes table and generate exit-code and experimental docs from the binary ([#624](https://github.com/PollyGlot/google-play-cli/issues/624)) ([5e42540](https://github.com/PollyGlot/google-play-cli/commit/5e42540ff9651d28611cd54ab62f14814853938a))
* **output:** consistent gplay-authored JSON shapes (dryRun marker, requires never null, no HTML escaping left) ([#636](https://github.com/PollyGlot/google-play-cli/issues/636)) ([04cd341](https://github.com/PollyGlot/google-play-cli/commit/04cd341c6d6b7856239ba3286f5474dd3deb69be))
* **output:** golden tests for JSON outputs and Edit lifecycle error paths ([#618](https://github.com/PollyGlot/google-play-cli/issues/618)) ([0428e2f](https://github.com/PollyGlot/google-play-cli/commit/0428e2fef050ae9c7993d3482ee67d04e4698c8a))
* **releases:** robust uploads and downloads (deadlines, resume backoff, signal handling) ([#619](https://github.com/PollyGlot/google-play-cli/issues/619)) ([7359969](https://github.com/PollyGlot/google-play-cli/commit/73599690e05607057eee6bc67955c36c529d9a2d))


### Performance Improvements

* parallel reads (limit 4) for images list/pull and apps audit ([#629](https://github.com/PollyGlot/google-play-cli/issues/629)) ([20b83e1](https://github.com/PollyGlot/google-play-cli/commit/20b83e1b7f6e620689c8938237c24fa5c75822af))

## [1.6.2](https://github.com/PollyGlot/google-play-cli/compare/v1.6.1...v1.6.2) (2026-09-26)


### Bug Fixes

* **auth:** exit 10 on a refused token exchange and never retry it ([#605](https://github.com/PollyGlot/google-play-cli/issues/605)) ([3d62b0f](https://github.com/PollyGlot/google-play-cli/commit/3d62b0f6713074d4e895f8e6b04fe85f24964ed5))
* **auth:** never echo the service-account value, redact gplay-authored stdout ([#606](https://github.com/PollyGlot/google-play-cli/issues/606)) ([5a10d62](https://github.com/PollyGlot/google-play-cli/commit/5a10d62adaf7ed135658743d4b387ef396de4b66))
* **build:** build on Go 1.27.1 from go.mod and keep Go modules current ([#610](https://github.com/PollyGlot/google-play-cli/issues/610)) ([81eef5a](https://github.com/PollyGlot/google-play-cli/commit/81eef5a149d4ff472b2a27580a813536264e5a8f))
* **retry:** request executor, retry decided by declared idempotency ([#611](https://github.com/PollyGlot/google-play-cli/issues/611)) ([df98729](https://github.com/PollyGlot/google-play-cli/commit/df98729ad9cb18ca819a4d6206ce46dd486ff7f6))

## [1.6.1](https://github.com/PollyGlot/google-play-cli/compare/v1.6.0...v1.6.1) (2026-09-23)


### Bug Fixes

* **iap:** reconcile gameRewardOffer on existing offers in iap apply ([#568](https://github.com/PollyGlot/google-play-cli/issues/568)) ([79d81f6](https://github.com/PollyGlot/google-play-cli/commit/79d81f6db9c4d2d7928dbce0cd81d1a2e6a8323f))
* **metadata:** create new locales with listings.update instead of a 404ing patch ([#570](https://github.com/PollyGlot/google-play-cli/issues/570)) ([cd28a9c](https://github.com/PollyGlot/google-play-cli/commit/cd28a9ce4016f6774165dd08d35767418e4ea22f))
* **metadata:** send the sniffed image media type on images.upload ([#567](https://github.com/PollyGlot/google-play-cli/issues/567)) ([7d56a1d](https://github.com/PollyGlot/google-play-cli/commit/7d56a1d84609904393d265e5b87261c58761f67f))
* **team:** mark manage-managed-play deprecated and warn on use ([#569](https://github.com/PollyGlot/google-play-cli/issues/569)) ([f40452a](https://github.com/PollyGlot/google-play-cli/commit/f40452aa71f134223e911fa4605689b9919591b1))

## [1.6.0](https://github.com/PollyGlot/google-play-cli/compare/v1.5.0...v1.6.0) (2026-09-16)


### Features

* **coverage:** declare redundant and parked dispositions in the API registry (ADR-0047) ([#557](https://github.com/PollyGlot/google-play-cli/issues/557)) ([b4372f7](https://github.com/PollyGlot/google-play-cli/commit/b4372f72532db1736eb6e4babaefcad844aaee12))


### Bug Fixes

* **subscriptions:** dedicated BASE_PLAN_NOT_DRAFT diagnostic code for a refused base plan delete ([#556](https://github.com/PollyGlot/google-play-cli/issues/556)) ([f6d1df1](https://github.com/PollyGlot/google-play-cli/commit/f6d1df1a77e243c5a6c00803211cc46319773d46))

## [1.5.0](https://github.com/PollyGlot/google-play-cli/compare/v1.4.1...v1.5.0) (2026-09-13)


### Features

* **edits:** add `edits validate` and `edits status --live` ([#544](https://github.com/PollyGlot/google-play-cli/issues/544)) ([#547](https://github.com/PollyGlot/google-play-cli/issues/547)) ([40ad498](https://github.com/PollyGlot/google-play-cli/commit/40ad4982bfe479ba3f73eacf0b1446580761a9e9))
* **iap:** reconcile purchase-option and offer lifecycle states in iap apply ([#551](https://github.com/PollyGlot/google-play-cli/issues/551)) ([a38b4ef](https://github.com/PollyGlot/google-play-cli/commit/a38b4ef86d818b1e74c18d4d912c3e13ae1214d4))
* **releases:** add `releases artifacts list` for uploaded APKs and bundles ([#548](https://github.com/PollyGlot/google-play-cli/issues/548)) ([6174a23](https://github.com/PollyGlot/google-play-cli/commit/6174a230a59cd01ed8ec8f3a5da76773561681bf))
* **subscriptions:** apply deletes removed draft base plans ([#549](https://github.com/PollyGlot/google-play-cli/issues/549)) ([19e0a4c](https://github.com/PollyGlot/google-play-cli/commit/19e0a4c276804e422938e623649365d4d0c6b638))
* **vitals:** --describe prints a metric set's freshness (vitals.*.get) ([#550](https://github.com/PollyGlot/google-play-cli/issues/550)) ([6cd04cc](https://github.com/PollyGlot/google-play-cli/commit/6cd04cc32bf7cfedaf3ef3e4553f59be64eec1d1))

## [1.4.1](https://github.com/PollyGlot/google-play-cli/compare/v1.4.0...v1.4.1) (2026-09-03)


### Bug Fixes

* **install-skills:** bump the skills pin to ship gplay-signing ([#499](https://github.com/PollyGlot/google-play-cli/issues/499)) ([f8139a0](https://github.com/PollyGlot/google-play-cli/commit/f8139a04b67cf9a15b3453082aad550b86fb42fa))

## [1.4.0](https://github.com/PollyGlot/google-play-cli/compare/v1.3.0...v1.4.0) (2026-08-31)


### Features

* agent-grade input/output hardening — repeated flags, truncation warnings, BCP-47 locales ([#489](https://github.com/PollyGlot/google-play-cli/issues/489)) ([c952b68](https://github.com/PollyGlot/google-play-cli/commit/c952b680e691cf1c97c4ee15b2a816326094d0c0))
* **diagnostics:** stable machine-readable diagnostic codes in the error envelope ([#487](https://github.com/PollyGlot/google-play-cli/issues/487)) ([93c9d45](https://github.com/PollyGlot/google-play-cli/commit/93c9d45eb4a792ab111667f2d0b322cca5c8cc91))
* **install-skills:** install from a pinned git commit, verified and reversible ([#485](https://github.com/PollyGlot/google-play-cli/issues/485)) ([118a574](https://github.com/PollyGlot/google-play-cli/commit/118a57487caab4319a85ef3f695a8f1f94a7a4f1))
* **releases:** local AAB/APK preflight before any upload byte ([#490](https://github.com/PollyGlot/google-play-cli/issues/490)) ([284e2a9](https://github.com/PollyGlot/google-play-cli/commit/284e2a929228fe0c3bebe7f24b5633d57c8c437b))
* **security:** credential redaction and path containment at the boundaries ([#486](https://github.com/PollyGlot/google-play-cli/issues/486)) ([118ccfb](https://github.com/PollyGlot/google-play-cli/commit/118ccfba75f29ea089b2939a2566dad38fc54ab2))

## [1.3.0](https://github.com/PollyGlot/google-play-cli/compare/v1.2.1...v1.3.0) (2026-08-28)


### Features

* **apps:** add `apps audit`, a read-only consistency sweep ([#488](https://github.com/PollyGlot/google-play-cli/issues/488)) ([f14fd0f](https://github.com/PollyGlot/google-play-cli/commit/f14fd0ff0bf89d7dbcfbdb255b7cab81c2cdd61b))
* **output:** honour GPLAY_DEFAULT_OUTPUT under the TTY-aware defaults ([#482](https://github.com/PollyGlot/google-play-cli/issues/482)) ([4447d1e](https://github.com/PollyGlot/google-play-cli/commit/4447d1e173134088bfce9a00bffdc747f4dcd2ef))
* **signing:** Play App Signing enrollment and KMS key rotation ([#484](https://github.com/PollyGlot/google-play-cli/issues/484)) ([6ed1956](https://github.com/PollyGlot/google-play-cli/commit/6ed1956ce235ff4ed85a1c33509ad966e509369c))
* **vitals:** query the anon RSS/swap and bitmap memory metric sets ([#483](https://github.com/PollyGlot/google-play-cli/issues/483)) ([100d331](https://github.com/PollyGlot/google-play-cli/commit/100d3315c10731b6482a94042ccdb3983aa913aa))

## [1.2.1](https://github.com/PollyGlot/google-play-cli/compare/v1.2.0...v1.2.1) (2026-08-19)


### Bug Fixes

* drop the em dash from help text, error messages, and the site copy ([#444](https://github.com/PollyGlot/google-play-cli/issues/444)) ([7e0efcf](https://github.com/PollyGlot/google-play-cli/commit/7e0efcfd29215470475f19627c78fbc5470e4c83))

## [1.2.0](https://github.com/PollyGlot/google-play-cli/compare/v1.1.0...v1.2.0) (2026-08-18)


### Features

* **appstore:** complete the hosted app review surface — upload, publish-status, update ([#443](https://github.com/PollyGlot/google-play-cli/issues/443)) ([4fef1a7](https://github.com/PollyGlot/google-play-cli/commit/4fef1a74a319b39c06bdbf1c85e85c35c4f86471))
* **kernel:** suggest near-match commands on unknown command ([#434](https://github.com/PollyGlot/google-play-cli/issues/434)) ([3e31b70](https://github.com/PollyGlot/google-play-cli/commit/3e31b703eb19521c77497064ba095ab2b208bb66))


### Bug Fixes

* **kernel:** route cobra Args validation through the exit-2 usage path ([#441](https://github.com/PollyGlot/google-play-cli/issues/441)) ([876f2c9](https://github.com/PollyGlot/google-play-cli/commit/876f2c9edc524efa92eacdeaf22788da2843b86f)), closes [#426](https://github.com/PollyGlot/google-play-cli/issues/426)

## [1.1.0](https://github.com/PollyGlot/google-play-cli/compare/v1.0.0...v1.1.0) (2026-08-16)


### Features

* **appstore:** `appstore catalog view` + `appstore catalog events list` ([#424](https://github.com/PollyGlot/google-play-cli/issues/424)) ([3e52822](https://github.com/PollyGlot/google-play-cli/commit/3e5282249105b610bb8907e929f7f99a706422cf)), closes [#397](https://github.com/PollyGlot/google-play-cli/issues/397) [#398](https://github.com/PollyGlot/google-play-cli/issues/398)
* **appstore:** `appstore create` — hosted app record + review-path entry point ([#423](https://github.com/PollyGlot/google-play-cli/issues/423)) ([f2d4e46](https://github.com/PollyGlot/google-play-cli/commit/f2d4e46b3d8526d4c2b251b93826bba8af542a88)), closes [#378](https://github.com/PollyGlot/google-play-cli/issues/378)


### Reverts

* keep .claude/ out of the public repo ([757fa7a](https://github.com/PollyGlot/google-play-cli/commit/757fa7a05fd49ca8853ab944e63527d035d94f8d))

## [1.0.0](https://github.com/PollyGlot/google-play-cli/compare/v0.18.0...v1.0.0) (2026-08-02)

**gplay is now GA.** For every command not marked `[experimental]`, names,
flags, semantics and exit codes will not change without a major bump.

**Upgrading from 0.x?** One thing changed: a missing `--confirm` now exits `3`
instead of `2`. Full details, and what the contract does and does not cover:
→ https://gplay.sh/docs/guides/migrate-to-1-0/

### ⚠ BREAKING CHANGES

* every missing --confirm refusal exits 3, not 2 ([#410](https://github.com/PollyGlot/google-play-cli/issues/410))

### Features

* **kernel:** per-command stability labels for the 1.0 Public contract ([#411](https://github.com/PollyGlot/google-play-cli/issues/411)) ([7f51ddf](https://github.com/PollyGlot/google-play-cli/commit/7f51ddf46e26414b82855a6da01567c265c2217c))


### Bug Fixes

* **compliance:** datasafety set exits 3 (not 2) when --confirm is missing ([#407](https://github.com/PollyGlot/google-play-cli/issues/407)) ([e4b197a](https://github.com/PollyGlot/google-play-cli/commit/e4b197af2ae4b5ceda9822805e7dc73633a876e8))
* every missing --confirm refusal exits 3, not 2 ([#410](https://github.com/PollyGlot/google-play-cli/issues/410)) ([a1f5d8d](https://github.com/PollyGlot/google-play-cli/commit/a1f5d8d42ed77bb3161d6301a7dbfedd2aceb540))

## [0.18.0](https://github.com/PollyGlot/google-play-cli/compare/v0.17.0...v0.18.0) (2026-07-29)


### Features

* **iap:** one-time-product declarative catalog — v2 writes, legacy-union pull (slice [#371](https://github.com/PollyGlot/google-play-cli/issues/371)) ([#403](https://github.com/PollyGlot/google-play-cli/issues/403)) ([5600615](https://github.com/PollyGlot/google-play-cli/commit/5600615723f4119f71a923184bf6e32928c0864c))
* **iap:** one-way legacy→v2 --migrate promotion (slice [#372](https://github.com/PollyGlot/google-play-cli/issues/372)) ([#404](https://github.com/PollyGlot/google-play-cli/issues/404)) ([fab8bc3](https://github.com/PollyGlot/google-play-cli/commit/fab8bc3c3bb78c3cb1403ea6324b026fb4845032))
* **subscriptions:** base plans + per-territory pricing (slice [#368](https://github.com/PollyGlot/google-play-cli/issues/368)) ([#400](https://github.com/PollyGlot/google-play-cli/issues/400)) ([5cb38e6](https://github.com/PollyGlot/google-play-cli/commit/5cb38e6516172c058cd12e2baa1b076ec7293bef))
* **subscriptions:** declarative catalog pull/apply — walking skeleton (slice [#367](https://github.com/PollyGlot/google-play-cli/issues/367)) ([#399](https://github.com/PollyGlot/google-play-cli/issues/399)) ([7a5762f](https://github.com/PollyGlot/google-play-cli/commit/7a5762f16f9e86641d5572be6c344892b867b5e4))
* **subscriptions:** gated subscriber price migration (slice [#370](https://github.com/PollyGlot/google-play-cli/issues/370)) ([#402](https://github.com/PollyGlot/google-play-cli/issues/402)) ([d6f9282](https://github.com/PollyGlot/google-play-cli/commit/d6f928293c9826427ff99fecb01761d120652a19))
* **subscriptions:** offers + declarative lifecycle state (slice [#369](https://github.com/PollyGlot/google-play-cli/issues/369)) ([#401](https://github.com/PollyGlot/google-play-cli/issues/401)) ([2e0c073](https://github.com/PollyGlot/google-play-cli/commit/2e0c073741f0eb8fa01a477f3366d25ed60c50c7))

## [0.17.0](https://github.com/PollyGlot/google-play-cli/compare/v0.16.0...v0.17.0) (2026-07-20)


### Features

* **apps:** variadic `apps add` + server-authoritative `apps accessible list` ([#364](https://github.com/PollyGlot/google-play-cli/issues/364), [#347](https://github.com/PollyGlot/google-play-cli/issues/347)) ([#376](https://github.com/PollyGlot/google-play-cli/issues/376)) ([17daff0](https://github.com/PollyGlot/google-play-cli/commit/17daff036d1b268ae68dec8734961e854c8419e3))

## [0.16.0](https://github.com/PollyGlot/google-play-cli/compare/v0.15.0...v0.16.0) (2026-07-20)


### Features

* **releases:** resumable uploads for large artifacts (PRD [#355](https://github.com/PollyGlot/google-play-cli/issues/355)) ([#360](https://github.com/PollyGlot/google-play-cli/issues/360)) ([ee13ab5](https://github.com/PollyGlot/google-play-cli/commit/ee13ab50733611c9b3eb89fb4a24eeabeb5f70a2))

## [0.15.0](https://github.com/PollyGlot/google-play-cli/compare/v0.14.0...v0.15.0) (2026-07-13)


### Features

* **reviews:** reviews history --from/--to range aggregation ([#332](https://github.com/PollyGlot/google-play-cli/issues/332)) ([#350](https://github.com/PollyGlot/google-play-cli/issues/350)) ([3cbf8a5](https://github.com/PollyGlot/google-play-cli/commit/3cbf8a5eb46b35b6f4bf89a3ec72234bcdbb78f5))

## [0.14.0](https://github.com/PollyGlot/google-play-cli/compare/v0.13.0...v0.14.0) (2026-07-11)


### Features

* **apps:** app icon retrieval — apps view icon + metadata images list --type ([#342](https://github.com/PollyGlot/google-play-cli/issues/342)) ([8fd5596](https://github.com/PollyGlot/google-play-cli/commit/8fd5596973e6ec124b919283fe6bc539b2126e13))
* **reviews:** reviews history reads monthly GCS CSV reports ([#94](https://github.com/PollyGlot/google-play-cli/issues/94)) ([#336](https://github.com/PollyGlot/google-play-cli/issues/336)) ([7f703a4](https://github.com/PollyGlot/google-play-cli/commit/7f703a4ccb1e055d3389cc9a1d135d078fbb856b))

## [0.13.0](https://github.com/PollyGlot/google-play-cli/compare/v0.12.1...v0.13.0) (2026-07-08)


### Features

* **releases:** releases upload accepts .apk via edits.apks.upload ([#334](https://github.com/PollyGlot/google-play-cli/issues/334)) ([649ecc7](https://github.com/PollyGlot/google-play-cli/commit/649ecc7ce5a1f4503ea3433661d355b769a878a9)), closes [#330](https://github.com/PollyGlot/google-play-cli/issues/330) [#118](https://github.com/PollyGlot/google-play-cli/issues/118)

## [0.12.1](https://github.com/PollyGlot/google-play-cli/compare/v0.12.0...v0.12.1) (2026-07-04)


### Bug Fixes

* **edits:** make the explicit Edit pin write crash-atomic ([#324](https://github.com/PollyGlot/google-play-cli/issues/324)) ([be16c79](https://github.com/PollyGlot/google-play-cli/commit/be16c7997348c12a28ac9ce5a9198830e394c73f))

## [0.12.0](https://github.com/PollyGlot/google-play-cli/compare/v0.11.0...v0.12.0) (2026-07-02)


### Features

* **games:** Play Games Services configuration — achievements & leaderboards CRUD ([#241](https://github.com/PollyGlot/google-play-cli/issues/241)) ([#315](https://github.com/PollyGlot/google-play-cli/issues/315)) ([66030bf](https://github.com/PollyGlot/google-play-cli/commit/66030bf02454a8d3c7dca63f49c037fb465ea947))

## [0.11.0](https://github.com/PollyGlot/google-play-cli/compare/v0.10.0...v0.11.0) (2026-06-30)


### Features

* **edits:** explicit Edit lifecycle — `gplay edits begin/commit/discard/status` ([#48](https://github.com/PollyGlot/google-play-cli/issues/48)) ([#318](https://github.com/PollyGlot/google-play-cli/issues/318)) ([c5e86d5](https://github.com/PollyGlot/google-play-cli/commit/c5e86d5879dff0fd116f05076733042be0cb5587))

## [0.10.0](https://github.com/PollyGlot/google-play-cli/compare/v0.9.0...v0.10.0) (2026-06-26)


### Features

* **orders:** `orders view <orderId>` single-order lookup (orders.get) ([#282](https://github.com/PollyGlot/google-play-cli/issues/282)) ([#314](https://github.com/PollyGlot/google-play-cli/issues/314)) ([0a87bea](https://github.com/PollyGlot/google-play-cli/commit/0a87bea6e3246f94067fdf8792eec9359af86b6d))
* **orders:** batch `orders view` + gated `orders refund` — completes PRD [#245](https://github.com/PollyGlot/google-play-cli/issues/245) ([#283](https://github.com/PollyGlot/google-play-cli/issues/283), [#284](https://github.com/PollyGlot/google-play-cli/issues/284)) ([#317](https://github.com/PollyGlot/google-play-cli/issues/317)) ([ef2b0d5](https://github.com/PollyGlot/google-play-cli/commit/ef2b0d54ec487f51170f39ce9a92b0c48679e632))

## [0.9.0](https://github.com/PollyGlot/google-play-cli/compare/v0.8.0...v0.9.0) (2026-06-22)


### Features

* **customapps:** create managed Google Play private apps ([#285](https://github.com/PollyGlot/google-play-cli/issues/285)) ([#303](https://github.com/PollyGlot/google-play-cli/issues/303)) ([3056b75](https://github.com/PollyGlot/google-play-cli/commit/3056b75a8d47bf1ec905b1c27ae264911f98b990))
* **releases:** generated APKs — list/download the APKs Play generates from an AAB ([#299](https://github.com/PollyGlot/google-play-cli/issues/299)) ([#305](https://github.com/PollyGlot/google-play-cli/issues/305)) ([2f55eb2](https://github.com/PollyGlot/google-play-cli/commit/2f55eb20991b08665935b23935a6a41d457559a6))
* **reviews:** `reviews view <reviewId>` single-review lookup (reviews.get) ([#298](https://github.com/PollyGlot/google-play-cli/issues/298)) ([#304](https://github.com/PollyGlot/google-play-cli/issues/304)) ([e3e30bd](https://github.com/PollyGlot/google-play-cli/commit/e3e30bd0b413080a3db2784e5d5397c6bdf217c8))

## [0.8.0](https://github.com/PollyGlot/google-play-cli/compare/v0.7.0...v0.8.0) (2026-06-18)


### Features

* **install-skills:** ship gplay install-skills to surface companion skills ([#266](https://github.com/PollyGlot/google-play-cli/issues/266)) ([#273](https://github.com/PollyGlot/google-play-cli/issues/273)) ([e76d3c9](https://github.com/PollyGlot/google-play-cli/commit/e76d3c9ac9366cb63a85ee644faff3526af69dbb))
* PRD [#243](https://github.com/PollyGlot/google-play-cli/issues/243) — Android Publisher long tail (sharing, recovery, device-tiers, expansion-files) ([#280](https://github.com/PollyGlot/google-play-cli/issues/280)) ([36d1916](https://github.com/PollyGlot/google-play-cli/commit/36d19162c0071176923c247e02f6544d08859ce2))
* **site:** agent-discovery surfaces — Markdown negotiation, Link headers, skills index ([#268](https://github.com/PollyGlot/google-play-cli/issues/268)) ([f33d5ff](https://github.com/PollyGlot/google-play-cli/commit/f33d5ff47e69f743f1df6b0dc12cb97fe1aaecd3))
* **team:** PRD [#271](https://github.com/PollyGlot/google-play-cli/issues/271) — team users view &lt;email&gt; ([#274](https://github.com/PollyGlot/google-play-cli/issues/274)) ([8ff37e9](https://github.com/PollyGlot/google-play-cli/commit/8ff37e95693e3989e5a80435943d4b9cab1055f6))

## [0.7.0](https://github.com/PollyGlot/google-play-cli/compare/v0.6.0...v0.7.0) (2026-06-16)


### Features

* ✓ success-confirmation on all payload-bearing Play-API mutations (DESIGN §8) ([#256](https://github.com/PollyGlot/google-play-cli/issues/256)) ([ec9c4a0](https://github.com/PollyGlot/google-play-cli/commit/ec9c4a0d2ac664024b078bc4dfcc8a98770d05b9))
* **releases:** upload ProGuard/R8 mappings — edits.deobfuscationfiles (PRD [#250](https://github.com/PollyGlot/google-play-cli/issues/250)) ([#264](https://github.com/PollyGlot/google-play-cli/issues/264)) ([4d84dc2](https://github.com/PollyGlot/google-play-cli/commit/4d84dc270d89a9c43ace1a4985f00bf3cf2295ec))
* **vitals:** Play Developer Reporting — crashes/ANR, errors, anomalies (PRD [#49](https://github.com/PollyGlot/google-play-cli/issues/49)) ([#263](https://github.com/PollyGlot/google-play-cli/issues/263)) ([cb8cc2e](https://github.com/PollyGlot/google-play-cli/commit/cb8cc2edba6e35ddfc9e997c0c8378558a03fb02))


### Bug Fixes

* **releases:** align versionCode value with other table keys ([#239](https://github.com/PollyGlot/google-play-cli/issues/239)) ([f8c31a5](https://github.com/PollyGlot/google-play-cli/commit/f8c31a58d4866691109668dcf93f7ba8a96a17a3))
* **releases:** reject non-regular AAB paths as exit 20, not transport errors ([#265](https://github.com/PollyGlot/google-play-cli/issues/265)) ([68e6cfa](https://github.com/PollyGlot/google-play-cli/commit/68e6cfa5a74b7e38a9e7e530c80fba07fb5a2119))

## [0.6.0](https://github.com/PollyGlot/google-play-cli/compare/v0.5.0...v0.6.0) (2026-06-11)


### Features

* **platform:** operational hardening — verified install, bounded runtime, environment-enforced authority ([#206](https://github.com/PollyGlot/google-play-cli/issues/206)) ([#219](https://github.com/PollyGlot/google-play-cli/issues/219)) ([8dc8b66](https://github.com/PollyGlot/google-play-cli/commit/8dc8b66b9b5c9730d411fc6ea28b2ffb88e739d1))


### Bug Fixes

* **ci:** grant attestations:write to release-please's reusable-workflow caller ([#225](https://github.com/PollyGlot/google-play-cli/issues/225)) ([6cd0fd1](https://github.com/PollyGlot/google-play-cli/commit/6cd0fd1bdceaf75c6abf69ff876a9a70618763df)), closes [#219](https://github.com/PollyGlot/google-play-cli/issues/219)

## [0.5.0](https://github.com/PollyGlot/google-play-cli/compare/v0.4.1...v0.5.0) (2026-06-08)


### Features

* **discovery:** offline androidpublisher v3 snapshot + tooling ([#52](https://github.com/PollyGlot/google-play-cli/issues/52)) ([#197](https://github.com/PollyGlot/google-play-cli/issues/197)) ([0819019](https://github.com/PollyGlot/google-play-cli/commit/0819019f74a1bfb387ced07fcde3268776f452d6))
* **schema:** gplay schema — embedded offline API introspection ([#199](https://github.com/PollyGlot/google-play-cli/issues/199), [#200](https://github.com/PollyGlot/google-play-cli/issues/200), [#201](https://github.com/PollyGlot/google-play-cli/issues/201)) ([#203](https://github.com/PollyGlot/google-play-cli/issues/203)) ([a4b3920](https://github.com/PollyGlot/google-play-cli/commit/a4b39209f5daca058d54bd46b2477e9bdc2b0ba0))

## [0.4.1](https://github.com/PollyGlot/google-play-cli/compare/v0.4.0...v0.4.1) (2026-06-04)


### Bug Fixes

* **auth:** defer keystore probe until a credential is actually needed ([#172](https://github.com/PollyGlot/google-play-cli/issues/172)) ([ca77148](https://github.com/PollyGlot/google-play-cli/commit/ca77148f892e4228112e5276df2ff72160568a32))
* **auth:** surface invalid-credential errors from EnsureAccount (absent vs invalid) ([#176](https://github.com/PollyGlot/google-play-cli/issues/176)) ([#182](https://github.com/PollyGlot/google-play-cli/issues/182)) ([ac4f9d7](https://github.com/PollyGlot/google-play-cli/commit/ac4f9d77d660a1d76bc150a95443eefa1a94f2b5))
* **cli:** map invalid-flag errors to exit 2 (CLI misuse, §9) ([#175](https://github.com/PollyGlot/google-play-cli/issues/175)) ([9c9b3de](https://github.com/PollyGlot/google-play-cli/commit/9c9b3de4d5ed11ff60d5c245c0d868ca02869566))
* **cli:** reject unknown subcommands on every group and the root (exit 2) ([#173](https://github.com/PollyGlot/google-play-cli/issues/173)) ([82c1711](https://github.com/PollyGlot/google-play-cli/commit/82c17110b22c44cc0f0731eefdec96c6621a9481))

## [0.4.0](https://github.com/PollyGlot/google-play-cli/compare/v0.3.0...v0.4.0) (2026-06-02)


### Features

* **team:** team management — users & grants (developer-account permissions) ([#147](https://github.com/PollyGlot/google-play-cli/issues/147)) ([#159](https://github.com/PollyGlot/google-play-cli/issues/159)) ([617268f](https://github.com/PollyGlot/google-play-cli/commit/617268f99245f7538d2199ed3147f0008010ae40))

## [0.3.0](https://github.com/PollyGlot/google-play-cli/compare/v0.2.0...v0.3.0) (2026-06-01)


### Features

* **apps,tracks:** App details (read+set) + Country availability (read-only) — PRD [#113](https://github.com/PollyGlot/google-play-cli/issues/113) ([#138](https://github.com/PollyGlot/google-play-cli/issues/138)) ([f6a172a](https://github.com/PollyGlot/google-play-cli/commit/f6a172a0bcb46956ca25965b6102f63163c07805))
* **compliance:** Data Safety declaration — write-only datasafety surface (PRD [#114](https://github.com/PollyGlot/google-play-cli/issues/114)) ([#140](https://github.com/PollyGlot/google-play-cli/issues/140), [#141](https://github.com/PollyGlot/google-play-cli/issues/141), [#142](https://github.com/PollyGlot/google-play-cli/issues/142)) ([#144](https://github.com/PollyGlot/google-play-cli/issues/144)) ([1c275d0](https://github.com/PollyGlot/google-play-cli/commit/1c275d0ec72f04c2d6be28a99badd498b49f339e))
* **metadata:** images family — list/pull/validate/apply (+prune) (PRD [#112](https://github.com/PollyGlot/google-play-cli/issues/112)) ([#139](https://github.com/PollyGlot/google-play-cli/issues/139)) ([366fa47](https://github.com/PollyGlot/google-play-cli/commit/366fa47ead89ba7b1faebb7ce1001475d7c6454c))
* **metadata:** listings family — list/pull/validate/apply (PRD [#50](https://github.com/PollyGlot/google-play-cli/issues/50)) ([#110](https://github.com/PollyGlot/google-play-cli/issues/110)) ([ee00165](https://github.com/PollyGlot/google-play-cli/commit/ee001659ae10e229fe861a74f072b4fbe3453ce4))
* **tracks:** closed tracks + testers — create/list/set + create hint (PRD [#117](https://github.com/PollyGlot/google-play-cli/issues/117)) ([#125](https://github.com/PollyGlot/google-play-cli/issues/125)) ([68fb3d1](https://github.com/PollyGlot/google-play-cli/commit/68fb3d135154d0e106acb5fd53bc6146414c6869))

## [0.2.0](https://github.com/PollyGlot/google-play-cli/compare/v0.1.0...v0.2.0) (2026-05-29)


### Features

* **install:** serve install script via gplay.sh Cloudflare Worker ([#87](https://github.com/PollyGlot/google-play-cli/issues/87)) ([f4ee120](https://github.com/PollyGlot/google-play-cli/commit/f4ee120a1c14d4e67df1a920a468db2c32e969d9))
* **reviews:** gplay reviews list (7-day window, auto-paginated, --stars filter) ([#61](https://github.com/PollyGlot/google-play-cli/issues/61)) ([#92](https://github.com/PollyGlot/google-play-cli/issues/92)) ([344879e](https://github.com/PollyGlot/google-play-cli/commit/344879edf5df8ad9e65b6e8faf38ec6147090fbf))
* **reviews:** gplay reviews reply — single + --batch ([#62](https://github.com/PollyGlot/google-play-cli/issues/62)) ([#96](https://github.com/PollyGlot/google-play-cli/issues/96)) ([dd0aab5](https://github.com/PollyGlot/google-play-cli/commit/dd0aab52af9b3bee071afa566255d1b0589c9dae))


### Bug Fixes

* **install:** print version via `gplay version`, not `--version` ([#88](https://github.com/PollyGlot/google-play-cli/issues/88)) ([37794b1](https://github.com/PollyGlot/google-play-cli/commit/37794b1bf566f43731ccc963532966550c24a7db))
* **worker:** source account_id from a CI variable so the minimal token can deploy ([#91](https://github.com/PollyGlot/google-play-cli/issues/91)) ([ff93fe2](https://github.com/PollyGlot/google-play-cli/commit/ff93fe26d261641c279b38569027328a20077cd9))

## [0.1.0](https://github.com/PollyGlot/google-play-cli/compare/v0.1.0-alpha.2...v0.1.0) (2026-05-29)


### Features

* **tracks:** gplay tracks list (cross-track view) ([#77](https://github.com/PollyGlot/google-play-cli/issues/77)) ([eafaa2c](https://github.com/PollyGlot/google-play-cli/commit/eafaa2ce1aec94aec7afaee20040fc494aa2199f))
* **tracks:** gplay tracks status (single-track deep view) ([#78](https://github.com/PollyGlot/google-play-cli/issues/78)) ([38e73c1](https://github.com/PollyGlot/google-play-cli/commit/38e73c1a94daaa34c0673d6a5e4d379e0a82454b))


### Bug Fixes

* **tracks:** tracks status JSON guard + un-mask markdown header test ([#79](https://github.com/PollyGlot/google-play-cli/issues/79)) ([3696643](https://github.com/PollyGlot/google-play-cli/commit/3696643795c4074379a61f30592ad7879b5237f0))


### Miscellaneous Chores

* graduate release to 0.1.0 ([#84](https://github.com/PollyGlot/google-play-cli/issues/84)) ([46399bc](https://github.com/PollyGlot/google-play-cli/commit/46399bc50bee85d7028eedf744c0995adf18d34b))

## [0.1.0-alpha.2] — 2026-05-26

Second pre-release. Lands the core Fastlane-replacement surface
(`releases upload`, `promote`, `rollout`) plus the Apps registry
foundation (`apps add`, `list`, `info`).

This is still **not** a stability commitment — `v0.1.0` stable arrives
once `tracks` and `reviews` ship.

### Added

- `gplay releases upload <aab>` — AAB upload through the Edits model
  (`insert edit` → upload bundle → `tracks.update` → `commit edit`),
  with `--track`, `--user-fraction`, and `--dry-run` flags.
- `gplay releases promote --from <track> --to <track>` — promote an
  already-uploaded build between tracks without re-uploading.
- `gplay releases rollout` — staged rollout state machine with
  `rollout` / `halt` / `resume` / `complete` subcommands and explicit
  user-fraction control.
- `gplay releases list` — read-only view of releases per track,
  backed by `tracks.get`.
- `gplay apps add` — register an app in the local registry with
  edits-validation against the Google Play Developer API
  (`edits.Validate` round-trip).
- `gplay apps list` — list registry entries scoped to the active
  account.
- `gplay apps info` — fetch app details and per-locale store listings
  (verbatim envelope from `details.get` + `listings.get`).
- `gplay apps remove` — drop an entry from the local registry. Purely
  local cleanup, no HTTP round-trip.

### Fixed

- `gplay version` — fall back to `debug.BuildInfo` when no ldflags
  metadata is embedded, so `go install …@latest` builds report a
  meaningful version instead of `dev`.

### Not in this release

- `gplay tracks list` / `status`
- `gplay reviews list` / `reply`
- `gplay vitals`, `metadata`, `subscriptions`, `iap`

## [0.1.0-alpha.1] — 2026-05-22

First public pre-release. The goal is to exercise the release pipeline
(GoReleaser, install paths) and unblock `go install …@latest` while the
functional surface is still small.

This is **not** a stability commitment. Expect breaking changes before
`v0.1.0`. The Fastlane-replacement story (`releases upload`, `tracks`,
`reviews`) lands in `v0.1.0` stable.

### Added

- `gplay auth login / logout / status / list / doctor` — full service-account
  lifecycle with explicit active-account selection.
- Auth keystore — OS-native backends (macOS Keychain, libsecret on Linux,
  Windows Credential Manager) with a `0600` file fallback when no native
  backend is available.
- Resolver precedence for the active account: explicit flag → environment
  variable (`GPLAY_SERVICE_ACCOUNT`) → keystore active account.
- `gplay auth doctor` — non-API sanity checks plus per-package round-trip
  validation against the Google Play Developer API.
- `gplay init` — cascading config foundation (project → user → defaults).
- Output dispatcher — TTY-aware `table` default, automatic `json` when piped,
  opt-in `markdown` mode (`--output markdown`).

### Not in this release

The following commands from the roadmap are **not** included yet:

- `gplay releases upload` / `promote` / `rollout`
- `gplay tracks list` / `status`
- `gplay reviews list` / `reply`
- `gplay apps add` / `list` / `info` / `remove` (Apps registry slice)
- `gplay vitals`, `metadata`, `subscriptions`, `iap`

These ship incrementally on the road to `v0.1.0` stable.

[0.1.0-alpha.2]: https://github.com/PollyGlot/google-play-cli/compare/v0.1.0-alpha.1...v0.1.0-alpha.2
[0.1.0-alpha.1]: https://github.com/PollyGlot/google-play-cli/releases/tag/v0.1.0-alpha.1
