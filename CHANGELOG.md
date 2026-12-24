# Changelog

## [2.4.1](https://github.com/mainmain-rl/tautulli-exporter/compare/v2.4.0...v2.4.1) (2026-12-24)


### Bug Fixes

* clear streams and sessions when Tautulli is down ([#83](https://github.com/mainmain-rl/tautulli-exporter/issues/83)) ([5e45571](https://github.com/mainmain-rl/tautulli-exporter/commit/5e45571418d20f713bf2dd701d377fc69cd20da0)), refs [#72](https://github.com/mainmain-rl/tautulli-exporter/issues/72)
* hide the password of TAUTULLI_URL in logs and errors ([#81](https://github.com/mainmain-rl/tautulli-exporter/issues/81)) ([bfbe6f8](https://github.com/mainmain-rl/tautulli-exporter/commit/bfbe6f8a539506fd5fcaaf64747682c5cef428c6))
* normalize TAUTULLI_URL, TAUTULLI_APIKEY and TAUTULLI_BASE_PATH ([#84](https://github.com/mainmain-rl/tautulli-exporter/issues/84)) ([494ad57](https://github.com/mainmain-rl/tautulli-exporter/commit/494ad57a5f667e4c966d16d0c5b8c31a098b58ce)), refs [#73](https://github.com/mainmain-rl/tautulli-exporter/issues/73)
* retry get_libraries until the first success ([#82](https://github.com/mainmain-rl/tautulli-exporter/issues/82)) ([0ad1f32](https://github.com/mainmain-rl/tautulli-exporter/commit/0ad1f3249a425e495f1701ed69a0c7dabe8fb85a))

## [2.4.0](https://github.com/mainmain-rl/tautulli-exporter/compare/v2.3.0...v2.4.0) (2026-12-22)


### Features

* add a /ready endpoint reflecting Tautulli scrape health ([#59](https://github.com/mainmain-rl/tautulli-exporter/issues/59)) ([c4fa4be](https://github.com/mainmain-rl/tautulli-exporter/commit/c4fa4be861b50de1189f0ee8e2eaefede3429b7e)), refs [#35](https://github.com/mainmain-rl/tautulli-exporter/issues/35)
* distroless image with a built-in healthcheck ([#60](https://github.com/mainmain-rl/tautulli-exporter/issues/60)) ([d6b77cb](https://github.com/mainmain-rl/tautulli-exporter/commit/d6b77cb8e2d7512fe252b5bda714e9e69b3d4a11))
* library and Plex server metrics ([#61](https://github.com/mainmain-rl/tautulli-exporter/issues/61)) ([4f29dca](https://github.com/mainmain-rl/tautulli-exporter/commit/4f29dcaa69026f64630b1c142a580e77390ea164))


### Bug Fixes

* **grafana:** readable legends in the Who's streaming row ([#65](https://github.com/mainmain-rl/tautulli-exporter/issues/65)) ([e3796c2](https://github.com/mainmain-rl/tautulli-exporter/commit/e3796c2ec421e5a0b622272fdd79fbf7ce8d29b9))

## [2.3.0](https://github.com/mainmain-rl/tautulli-exporter/compare/v2.2.0...v2.3.0) (2026-12-17)


### Features

* expose tautulli_exporter_build_info ([#48](https://github.com/mainmain-rl/tautulli-exporter/issues/48)) ([55b93d1](https://github.com/mainmain-rl/tautulli-exporter/commit/55b93d1ba4b69f0d58b08f5a357c7f8f14a7152d))
* LOG_FORMAT=json for structured logs ([#51](https://github.com/mainmain-rl/tautulli-exporter/issues/51)) ([15f6e41](https://github.com/mainmain-rl/tautulli-exporter/commit/15f6e412516fb4557a327a22c205165fd43c023f))
* per-user stream count and bandwidth metrics ([#49](https://github.com/mainmain-rl/tautulli-exporter/issues/49)) ([62a68ad](https://github.com/mainmain-rl/tautulli-exporter/commit/62a68ad9019ab33b2f5bb54328e7403e03c061bf)), refs [#38](https://github.com/mainmain-rl/tautulli-exporter/issues/38)
* TAUTULLI_CA_FILE to trust a custom CA for Tautulli HTTPS ([#50](https://github.com/mainmain-rl/tautulli-exporter/issues/50)) ([57a6fab](https://github.com/mainmain-rl/tautulli-exporter/commit/57a6fab731dbe7481e550151d5b45fd4a80973b9)), refs [#42](https://github.com/mainmain-rl/tautulli-exporter/issues/42)


### Code Refactoring

* replace Gin with net/http ([#54](https://github.com/mainmain-rl/tautulli-exporter/issues/54)) ([00a60af](https://github.com/mainmain-rl/tautulli-exporter/commit/00a60af1eac0373ecbe2adca4beca8220f926986))

## [2.2.0](https://github.com/mainmain-rl/tautulli-exporter/compare/v2.1.1...v2.2.0) (2026-12-17)


### Bug Fixes

* **build:** inject version at build time via ldflags ([#21](https://github.com/mainmain-rl/tautulli-exporter/issues/21)) ([7650780](https://github.com/mainmain-rl/tautulli-exporter/commit/76507801016cddacc816f2e8b43eb3bb1fde3e48))
* **ci:** drop bare major tag from semver image tags ([#20](https://github.com/mainmain-rl/tautulli-exporter/issues/20)) ([92036b0](https://github.com/mainmain-rl/tautulli-exporter/commit/92036b0e85953523e01550770c711921ce5a57a9))
* **client:** redact the API key from request errors ([#22](https://github.com/mainmain-rl/tautulli-exporter/issues/22)) ([976c46e](https://github.com/mainmain-rl/tautulli-exporter/commit/976c46e96ebc5ff75bd89a20e307b1e0dd5bbc55))
* **deps:** patch 34 known vulnerabilities (Go 1.26.12, x/net, quic-go) ([#28](https://github.com/mainmain-rl/tautulli-exporter/issues/28)) ([264be55](https://github.com/mainmain-rl/tautulli-exporter/commit/264be557a49939572e99efef954679f065368eb3))
* shutdown-aware scrapes, structured logs, stricter config parsing ([#26](https://github.com/mainmain-rl/tautulli-exporter/issues/26)) ([985e574](https://github.com/mainmain-rl/tautulli-exporter/commit/985e574c53b3f5afa7efb09e95848c7a17775c59))
