# Changelog

## [1.6.1](https://github.com/slice-soft/ss-keel-otel/compare/v1.6.0...v1.6.1) (2026-12-05)


### Bug Fixes

* **deps:** require ss-keel-core v0.17.0 ([#23](https://github.com/slice-soft/ss-keel-otel/issues/23)) ([24fb821](https://github.com/slice-soft/ss-keel-otel/commit/24fb8211da5f2b3c5396ce57bf0162d067b9bb38))

## [1.6.0](https://github.com/slice-soft/ss-keel-otel/compare/v1.5.0...v1.6.0) (2026-11-30)


### Features

* trace routes other addons register; skip DevPanel requests ([#21](https://github.com/slice-soft/ss-keel-otel/issues/21)) ([89bf47d](https://github.com/slice-soft/ss-keel-otel/commit/89bf47d3129ee0511420830ac0b1cf6bccc5dd99))

## [1.5.0](https://github.com/slice-soft/ss-keel-otel/compare/v1.4.1...v1.5.0) (2026-11-30)


### Features

* require Go 1.26 ([#19](https://github.com/slice-soft/ss-keel-otel/issues/19)) ([409eec8](https://github.com/slice-soft/ss-keel-otel/commit/409eec85ccb6e0d748b139c2b58b5aa74109086b))

## [1.4.1](https://github.com/slice-soft/ss-keel-otel/compare/v1.4.0...v1.4.1) (2026-11-30)


### Bug Fixes

* copy the client address before the span outlives the request ([#17](https://github.com/slice-soft/ss-keel-otel/issues/17)) ([4a4b153](https://github.com/slice-soft/ss-keel-otel/commit/4a4b1531990d7fa18f8ab5bc00e80dba8bb3f62d))

## [1.4.0](https://github.com/slice-soft/ss-keel-otel/compare/v1.3.0...v1.4.0) (2026-11-29)


### Features

* default the service name to app.name ([#15](https://github.com/slice-soft/ss-keel-otel/issues/15)) ([31e6e04](https://github.com/slice-soft/ss-keel-otel/commit/31e6e0491a41dbcf39fbc2a81e59fbd965365004))


### Bug Fixes

* default the service name to app.name ([31e6e04](https://github.com/slice-soft/ss-keel-otel/commit/31e6e0491a41dbcf39fbc2a81e59fbd965365004))

## [1.3.0](https://github.com/slice-soft/ss-keel-otel/compare/v1.2.0...v1.3.0) (2026-11-28)


### Features

* HTTP server metrics and spans that follow the semantic conventions ([#12](https://github.com/slice-soft/ss-keel-otel/issues/12)) ([dca11ab](https://github.com/slice-soft/ss-keel-otel/commit/dca11abc6d528c683105680829bc28a8b7d3a48f))

## [1.2.0](https://github.com/slice-soft/ss-keel-otel/compare/v1.1.2...v1.2.0) (2026-11-28)


### Features

* stream span events to DevPanel ([#10](https://github.com/slice-soft/ss-keel-otel/issues/10)) ([1d0a2ad](https://github.com/slice-soft/ss-keel-otel/commit/1d0a2ad03c0c22a84467e5a21f3f4f091a978535))

## [1.1.2](https://github.com/slice-soft/ss-keel-otel/compare/v1.1.1...v1.1.2) (2026-05-08)


### Bug Fixes

* update logger type in setupOtel function to use contracts.Logger ([#8](https://github.com/slice-soft/ss-keel-otel/issues/8)) ([6f82da1](https://github.com/slice-soft/ss-keel-otel/commit/6f82da1df82d1c14170bf594a16610f39763e4a0))

## [1.1.1](https://github.com/slice-soft/ss-keel-otel/compare/v1.1.0...v1.1.1) (2026-05-06)


### Bug Fixes

* clone URL path string to prevent unintended modifications ([#6](https://github.com/slice-soft/ss-keel-otel/issues/6)) ([f50523f](https://github.com/slice-soft/ss-keel-otel/commit/f50523f1fabc82657b6007971e6fa97db3651378))

## [1.1.0](https://github.com/slice-soft/ss-keel-otel/compare/v1.0.0...v1.1.0) (2026-05-06)


### Features

* enhance OTel middleware to resolve HTTP status codes accurately ([#3](https://github.com/slice-soft/ss-keel-otel/issues/3)) ([67ea404](https://github.com/slice-soft/ss-keel-otel/commit/67ea4042ddd1d5a9b846e8e045c46f01cf1c95e7))

## 1.0.0 (2026-05-06)


### Features

* remove myaddon and implement OpenTelemetry provider ([#1](https://github.com/slice-soft/ss-keel-otel/issues/1)) ([8aec7d7](https://github.com/slice-soft/ss-keel-otel/commit/8aec7d742a4aa0ab49ebb90e9a34de49e3965ab1))
