# Changelog

All notable changes to deploq are documented here.

## [0.1.5](https://github.com/us/deploq/compare/v0.1.4...v0.1.5) (2027-01-02)


### Bug Fixes

* **deploy:** hide passwords in URLs in the log of deploy commands ([5f8f1aa](https://github.com/us/deploq/commit/5f8f1aaf60d4ea7b3e5cf5d2d83add2730495fcb))
* **deploy:** keep projects in one clone and manual deploys from failing ([48ecebe](https://github.com/us/deploq/commit/48ecebee7751c5bcb0cfe30be54cf9d605d6288d))
* **deploy:** know the clone of a project folder behind a symlink ([2658b10](https://github.com/us/deploq/commit/2658b10d026c1f19b6a5f9b31446233fe431bc0d))
* **webhook:** accept big pushes and release tags with + or @ ([80b6302](https://github.com/us/deploq/commit/80b630283f31bf40c15af997457567141be6bdf3))
* **webhook:** skip release actions other than published ([8cc017d](https://github.com/us/deploq/commit/8cc017df44ceb44f2eff9fb31462beb6735591d3))

## [0.1.4](https://github.com/us/deploq/compare/v0.1.3...v0.1.4) (2027-01-01)


### Bug Fixes

* **deploy:** hide a token that git repeats from the remote URL ([b235746](https://github.com/us/deploq/commit/b23574612ea3bccbb5c1ba178b53a7af8f26a927))
* **github:** keep the CI gate working through dots and outages ([feab623](https://github.com/us/deploq/commit/feab623a6191b728db7aa08eb7bca379239e9490))

## [0.1.3](https://github.com/us/deploq/compare/v0.1.2...v0.1.3) (2027-01-01)


### Features

* **deploy:** let a deploy that ran out of time clean up ([09ced62](https://github.com/us/deploq/commit/09ced62178bb82622fba2b689dc679a8cb57a95e))


### Bug Fixes

* **deploy:** keep a deploy that ends right at its limit a success ([3d31759](https://github.com/us/deploq/commit/3d31759793a4738826201be359b6fa09e44bbcef))
* **server:** start no new deploy after the stop signal ([3930f52](https://github.com/us/deploq/commit/3930f52956eac8b4b43a65581ad4beb9e63b55e0))

## [0.1.2](https://github.com/us/deploq/compare/v0.1.1...v0.1.2) (2027-01-01)


### Features

* **server:** show the running and the waiting deploy in the status ([cc9ea15](https://github.com/us/deploq/commit/cc9ea155690b586e62ec259f04dc88969b7aa907))


### Bug Fixes

* **server:** keep sha and step in the status for the finished deploy ([90e55d0](https://github.com/us/deploq/commit/90e55d0a60259758606df07a2d141ec0f8dd0fd8))

## [0.1.1](https://github.com/us/deploq/compare/v0.1.0...v0.1.1) (2027-01-01)


### Features

* **deploy:** give the failure hook the last lines of the output ([678244e](https://github.com/us/deploq/commit/678244e1e7976c86ff74f3887fb03a354aee2d79))


### Bug Fixes

* **deploy:** hide a secret that is printed without its outer spaces ([1f1fd48](https://github.com/us/deploq/commit/1f1fd48af972ec9a041b8dc19c147b903dd55a1e))

## [0.1.0](https://github.com/us/deploq/compare/v0.0.3...v0.1.0) (2027-01-01)


### ⚠ BREAKING CHANGES

* **config:** require_status_checks now needs required_check_names, the names of the GitHub check runs to wait for. Without them deploq does not start.

### Features

* add per-project deploy_command hook ([0496f62](https://github.com/us/deploq/commit/0496f62009a3f099bbb0e257fa20b056599169d6))
* **gate:** gate deploys on GitHub check-runs with a name allowlist ([3c8c1e6](https://github.com/us/deploq/commit/3c8c1e61e5c63f6cb1e7a3b67abc91d38e34acf9))
* inject DEPLOQ_PROJECT/DEPLOQ_SHA into deploy_command env ([136b783](https://github.com/us/deploq/commit/136b78341a5c387eb7a676fd738c80a8db931085))


### Bug Fixes

* **build:** build with Go 1.27.5 ([f2f13ba](https://github.com/us/deploq/commit/f2f13bae61cea636f9b417d5df43ad901dfe1c03))
* **cli:** make init and validate say what to do next ([391819e](https://github.com/us/deploq/commit/391819ea6e598ebf786f0ee75f303c8112b23fb9))
* **config:** load every documented configuration and correct the docs ([a45a6f7](https://github.com/us/deploq/commit/a45a6f790c3e408767c70982fed525ca0a13cae5))
* **deploy:** coalesce webhooks to latest + kill deploy process group ([07acd5d](https://github.com/us/deploq/commit/07acd5d6258420cdb7ff475884935cd61e6b5a3b))
* **deploy:** do not lose a push or a release that arrives during a deploy ([cae600c](https://github.com/us/deploq/commit/cae600cb2eb271c6b23fad2964b65519f34b90fc))
* **deploy:** keep a deploy alive when it prints more than 1 MiB ([52f5fca](https://github.com/us/deploq/commit/52f5fca7eeb2bd41c6df6ed9b0fcc0d8d70ec02c))
* **deploy:** log the requested commit and the duration of each deploy ([687b711](https://github.com/us/deploq/commit/687b71146e6156657fd259a36f5e71acc8f4534d))
* **deploy:** retry a git fetch that fails on a transient remote error ([3ae5f09](https://github.com/us/deploq/commit/3ae5f09939f8aaa837faff707e280ee3f2e1eb6f))
* pass error message to on_failure hook via DEPLOQ_ERROR env var ([2dacece](https://github.com/us/deploq/commit/2dacececb39c37440a4ce76c80b0fb49b943d911))
* **server:** name the cause when a GitHub webhook sends forms ([fd2c9ef](https://github.com/us/deploq/commit/fd2c9efcb859b947d8fb2a604237e0719371faf5))

## v0.0.3

- **Event Type Filtering** — Configure which webhook events trigger deploys via `trigger: [push, release]`. Ping events return 200 pong. Unsupported event types are rejected.
- **Deploy Failure Handling** — New `/status/{project}` endpoint returns last deploy result with SHA, step, timestamp, and error. Optional `on_failure` shell hook runs on deploy failure with env vars (`DEPLOQ_PROJECT`, `DEPLOQ_SHA`, `DEPLOQ_STEP`, `DEPLOQ_ERROR`).
- **CI Status Check** — Poll GitHub commit status API before deploying when `require_status_checks: true`. Configurable `status_check_max_wait` with backoff strategy. Fails fast if token is missing.
- **Input Validation** — Tag names, ref names, owner/repo validated with regex. SHA format validation. Path traversal prevention on release events.
- **Safety Improvements** — TOCTOU race fix in repo info cache, UTF-8 safe env value sanitization with null byte filtering, graceful shutdown with 5-minute deploy wait timeout, `defaultBackoff` slice isolation.

## v0.0.2

- **Binary Releases** — Multi-platform release workflow (linux/darwin, amd64/arm64).
- **Install Instructions** — Updated docs with binary releases and `go install`.

## v0.0.1

- **Initial Release** — Webhook-based Docker Compose deploy tool with GitHub HMAC-SHA256 and generic token verification, branch filtering, deploy locking, and graceful shutdown.
