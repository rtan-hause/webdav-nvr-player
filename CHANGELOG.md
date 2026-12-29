# Changelog

## [0.4.1](https://github.com/rtan-hause/webdav-nvr-player/compare/v0.4.0...v0.4.1) (2026-12-29)


### Bug Fixes

* **deps:** update module github.com/jackc/pgx/v5 to v5.14.0 ([#125](https://github.com/rtan-hause/webdav-nvr-player/issues/125)) ([e4dd146](https://github.com/rtan-hause/webdav-nvr-player/commit/e4dd14635ac9514b69f7c4925befd3fb9e31c74d))
* **deps:** update module github.com/jackc/pgx/v5 to v5.14.1 ([#128](https://github.com/rtan-hause/webdav-nvr-player/issues/128)) ([b46748e](https://github.com/rtan-hause/webdav-nvr-player/commit/b46748e2179138d7ef767a2a16c1c84a3126f1ec))
* **deps:** update module golang.org/x/crypto to v0.61.0 ([#95](https://github.com/rtan-hause/webdav-nvr-player/issues/95)) ([aebe750](https://github.com/rtan-hause/webdav-nvr-player/commit/aebe75095e8957adb6a063b0d28a4b68e20ff604))
* **deps:** update module golang.org/x/crypto to v0.62.0 ([#111](https://github.com/rtan-hause/webdav-nvr-player/issues/111)) ([bbfe4ac](https://github.com/rtan-hause/webdav-nvr-player/commit/bbfe4accccfc2c7eeb341bf491687f153af0faf3))
* **deps:** update module golang.org/x/image to v0.49.0 ([#96](https://github.com/rtan-hause/webdav-nvr-player/issues/96)) ([6f5a341](https://github.com/rtan-hause/webdav-nvr-player/commit/6f5a34159b369cbb4c7c9e9e6336c96359630ac6))

## [0.4.0](https://github.com/rtan-hause/webdav-nvr-player/compare/v0.3.1...v0.4.0) (2026-12-09)


### Features

* add a Today button to the day navigator ([#63](https://github.com/rtan-hause/webdav-nvr-player/issues/63)) ([f343cfd](https://github.com/rtan-hause/webdav-nvr-player/commit/f343cfd073d87856f83b3d987f312a6f03d53104))
* add passkeys and proof of identity for the app lock ([#68](https://github.com/rtan-hause/webdav-nvr-player/issues/68)) ([fa2a554](https://github.com/rtan-hause/webdav-nvr-player/commit/fa2a5549eb5f6bc9f77072df2d937009c9ca2305))
* download a clip, or just part of it ([#64](https://github.com/rtan-hause/webdav-nvr-player/issues/64)) ([3073898](https://github.com/rtan-hause/webdav-nvr-player/commit/30738988253b9569ef794385968a8ad742e871be))
* give OIDC users a users row keyed on issuer and subject ([#66](https://github.com/rtan-hause/webdav-nvr-player/issues/66)) ([c495b88](https://github.com/rtan-hause/webdav-nvr-player/commit/c495b8870801c45e5b839d9ff959aa0052459098))
* lock the app after time away until a passkey unlocks it ([#69](https://github.com/rtan-hause/webdav-nvr-player/issues/69)) ([7823127](https://github.com/rtan-hause/webdav-nvr-player/commit/78231276c915d52e1542052a0bbc93c6084e6463))
* make the player installable as a phone app ([#65](https://github.com/rtan-hause/webdav-nvr-player/issues/65)) ([29f47bd](https://github.com/rtan-hause/webdav-nvr-player/commit/29f47bdb5fe6bb45757dd31793d0a8702925b46c))
* work out the app lock's passkey domain from PUBLIC_URL ([#67](https://github.com/rtan-hause/webdav-nvr-player/issues/67)) ([aefcb25](https://github.com/rtan-hause/webdav-nvr-player/commit/aefcb25f5f37f7d1de5ec3247d6c5ff589fe2e99))


### Bug Fixes

* **deps:** update module github.com/coreos/go-oidc/v3 to v3.22.0 ([#83](https://github.com/rtan-hause/webdav-nvr-player/issues/83)) ([603b72d](https://github.com/rtan-hause/webdav-nvr-player/commit/603b72dbcd5f7c233d4f3b8f63ab1a2832e36dc3))
* **deps:** update module golang.org/x/crypto to v0.60.0 ([#88](https://github.com/rtan-hause/webdav-nvr-player/issues/88)) ([e7b010c](https://github.com/rtan-hause/webdav-nvr-player/commit/e7b010c5dda4210561d28b19a4eeab0afe54f3d2))
* **deps:** update module modernc.org/sqlite to v1.64.0 ([#77](https://github.com/rtan-hause/webdav-nvr-player/issues/77)) ([fb5eb1d](https://github.com/rtan-hause/webdav-nvr-player/commit/fb5eb1da1e8c177578e52ab66ca729cf3ba80ff9))

## [0.3.1](https://github.com/rtan-hause/webdav-nvr-player/compare/v0.3.0...v0.3.1) (2026-11-28)


### Bug Fixes

* read unifi clip times with their UTC offset ([#58](https://github.com/rtan-hause/webdav-nvr-player/issues/58)) ([8570d76](https://github.com/rtan-hause/webdav-nvr-player/commit/8570d761fa51fadbf17163e2044757549c183d89))

## [0.3.0](https://github.com/rtan-hause/webdav-nvr-player/compare/v0.2.1...v0.3.0) (2026-11-28)


### Features

* add unifi profile and per-folder camera profiles ([#55](https://github.com/rtan-hause/webdav-nvr-player/issues/55)) ([c570644](https://github.com/rtan-hause/webdav-nvr-player/commit/c5706443820995eaea887ffea4fa54d833762501))


### Bug Fixes

* **deps:** update module github.com/jackc/pgx/v5 to v5.13.0 ([#32](https://github.com/rtan-hause/webdav-nvr-player/issues/32)) ([194cb39](https://github.com/rtan-hause/webdav-nvr-player/commit/194cb39ca3b98f432e4564e7128f1beed472dcba))
* **deps:** update module golang.org/x/crypto to v0.59.0 ([#31](https://github.com/rtan-hause/webdav-nvr-player/issues/31)) ([cb27650](https://github.com/rtan-hause/webdav-nvr-player/commit/cb27650a70e98db585c688110dfd86aaca5f5731))
* **deps:** update module golang.org/x/image to v0.48.0 ([#27](https://github.com/rtan-hause/webdav-nvr-player/issues/27)) ([4884733](https://github.com/rtan-hause/webdav-nvr-player/commit/48847337e20822e0d0108b584abe78c5cb941929))
* **deps:** update module golang.org/x/oauth2 to v0.38.0 ([#22](https://github.com/rtan-hause/webdav-nvr-player/issues/22)) ([4962f63](https://github.com/rtan-hause/webdav-nvr-player/commit/4962f63dda5d49eacf5150466e35d6afb3b5f9ef))
* **deps:** update module modernc.org/sqlite to v1.63.0 ([#43](https://github.com/rtan-hause/webdav-nvr-player/issues/43)) ([fea228a](https://github.com/rtan-hause/webdav-nvr-player/commit/fea228aaf44c3e7ad85362396c90378f7cd18109))

## [0.2.1](https://github.com/rtan-hause/webdav-nvr-player/compare/v0.2.0...v0.2.1) (2026-11-08)


### Bug Fixes

* ignore local .todo file ([#15](https://github.com/rtan-hause/webdav-nvr-player/issues/15)) ([9572689](https://github.com/rtan-hause/webdav-nvr-player/commit/95726897525a72ad4f073bd268efcd251105b83a))

## [0.2.0](https://github.com/rtan-hause/webdav-nvr-player/compare/v0.1.1...v0.2.0) (2026-11-08)


### Features

* Initial commit ([5db76e0](https://github.com/rtan-hause/webdav-nvr-player/commit/5db76e0a35db611d6848a083304c8255ab879be9))
* New commit, new docs, updated gha ([96b45bf](https://github.com/rtan-hause/webdav-nvr-player/commit/96b45bff064d9d16d3b2f009aa0196af4656a684))
* WebDAV NVR player with indexing, streaming and the Split UI ([1417e88](https://github.com/rtan-hause/webdav-nvr-player/commit/1417e880648c9ecc456906584e9d6ced73578521))


### Bug Fixes

* Fixing timeline scrubbing ([0f83dbd](https://github.com/rtan-hause/webdav-nvr-player/commit/0f83dbd5475be3bbcdc268d7beb158daa3d722f8))
* **gha:** Less gha ([8b39612](https://github.com/rtan-hause/webdav-nvr-player/commit/8b39612668a3f5b9ed19b05793182540f19d9ab2))
* **gha:** Updating gha runners to use self-hosted ([b645710](https://github.com/rtan-hause/webdav-nvr-player/commit/b6457102d9d61142bfb7854adff7647995450e6f))
* **gha:** Updating gha with correct tokens and versions ([4203c92](https://github.com/rtan-hause/webdav-nvr-player/commit/4203c9268db9dde8ebe7ca6cec2ef9597b2b11c9))
* **main:** release 0.1.1 ([edc3438](https://github.com/rtan-hause/webdav-nvr-player/commit/edc3438b2cc331d14465791e8923ba80ae9159a3))
* **main:** release 0.1.1 ([08d4258](https://github.com/rtan-hause/webdav-nvr-player/commit/08d425892cc449fdb5f797422f09d961f44416b1))
* **release-please:** Fixing the conventional commit of a docker image release ([b7d23a9](https://github.com/rtan-hause/webdav-nvr-player/commit/b7d23a9ecfe434b49f9f4f7d9687fdcc255d29e5))

## [0.1.1](https://github.com/rtan-hause/webdav-nvr-player/compare/v0.1.0...v0.1.1) (2026-11-07)


### Bug Fixes

* Fixing timeline scrubbing ([c8f532f](https://github.com/rtan-hause/webdav-nvr-player/commit/c8f532f706129348f0027f57f3af3fff1173dd81))
* **gha:** Less gha ([c28b82d](https://github.com/rtan-hause/webdav-nvr-player/commit/c28b82d7ad97456235fc507858c91b07ded56016))
* **gha:** Updating gha runners to use self-hosted ([6a6afde](https://github.com/rtan-hause/webdav-nvr-player/commit/6a6afde3e38dbe709a08f63ffd9675cff347da14))
* **release-please:** Fixing the conventional commit of a docker image release ([0f06471](https://github.com/rtan-hause/webdav-nvr-player/commit/0f06471133c3b096f7b69c2a78d00f1ec17cc9e9))

## 0.1.0 (2026-11-07)


### Features

* Initial commit ([eb1daac](https://github.com/rtan-hause/webdav-nvr-player/commit/eb1daac7bf807b7a0e54eddb8393958bd8cb0a78))
* WebDAV NVR player with indexing, streaming and the Split UI ([2a93bf4](https://github.com/rtan-hause/webdav-nvr-player/commit/2a93bf4d1aadaf1e0b9975ac41b65dd528746ad0))


### Bug Fixes

* **gha:** Updating gha with correct tokens and versions ([1f62805](https://github.com/rtan-hause/webdav-nvr-player/commit/1f62805ab10d288bd2f98cf64d0fc578f6f857dd))
