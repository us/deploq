<p align="center">
  <img src="docs/images/hero.jpg" height="120" alt="deploq" />
</p>
<p align="center">Lightweight webhook deploy tool for Docker Compose. Single binary, needs only git and docker.</p>
<p align="center">
  <a href="https://github.com/us/deploq/releases"><img src="https://img.shields.io/github/v/release/us/deploq" alt="Release"></a>
  <a href="https://github.com/us/deploq/actions"><img src="https://img.shields.io/github/actions/workflow/status/us/deploq/ci.yml?branch=main" alt="CI"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/us/deploq" alt="License"></a>
  <a href="https://github.com/us/deploq/stargazers"><img src="https://img.shields.io/github/stars/us/deploq" alt="Stars"></a>
</p>
<p align="center">
  <a href="#quick-start">Quick Start</a> •
  <a href="docs/">Documentation</a> •
  <a href="CHANGELOG.md">Changelog</a> •
  <a href="README.zh-CN.md">中文</a>
</p>

## What's New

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

## Why deploq?

Most deploy tools are either too complex (Kubernetes, Ansible) or too fragile (bare shell scripts). deploq sits in the sweet spot: a single binary that receives webhooks and runs `docker compose up`. No agents, no YAML templating engines, no cluster management.

- **One binary** — download, configure, run
- **Config-driven** — YAML with env var interpolation
- **Secure by default** — HMAC-SHA256 verification, secret validation, input sanitization
- **Production-ready** — graceful shutdown, deploy locking, failure hooks

## Features

- **GitHub & Generic webhooks** — HMAC-SHA256 or token-based verification
- **Event filtering** — trigger on `push`, `release`, or both
- **CI status checks** — wait for GitHub CI to pass before deploying
- **Failure hooks** — run shell commands on deploy failure (Slack, email, etc.)
- **Deploy status API** — `/status/{project}` returns last deploy result
- **Concurrent safety** — per-project locking, duplicate SHA detection
- **Graceful shutdown**: waits up to 5 minutes for a running deploy, [not under systemd](docs/pages/production.md)

## Quick Start

```bash
# Install
curl -L https://github.com/us/deploq/releases/latest/download/deploq-linux-amd64 -o deploq
chmod +x deploq && sudo mv deploq /usr/local/bin/

# Or with Go
go install github.com/us/deploq/cmd/deploq@latest

# Generate config & start
deploq init          # prints the lines that set your project's secret: run them
deploq validate
deploq serve
```

The server needs `git` and, unless you set `deploy_command`, `docker compose`. The project folder is a git clone whose `origin` the user running deploq can fetch.

## Configuration

```yaml
listen: ":9090"

projects:
  backend:
    path: /home/deploy/backend
    branch: main
    secret: "${DEPLOQ_SECRET_BACKEND}"
    compose_file: docker-compose.prod.yml  # default: docker-compose.yml
    deploy_timeout: 15m                     # default: 15m
    trigger: [push]                         # push and/or release, default: [push]
    require_status_checks: true             # default: false, needs DEPLOQ_GITHUB_TOKEN
    required_check_names: [build, test]     # the GitHub check runs that must pass
    status_check_max_wait: 10m              # default: 5m
    on_failure: |
      curl -s -X POST "${SLACK_WEBHOOK}" -H 'Content-Type: application/json' \
        -d "{\"text\":\"Deploy of $DEPLOQ_PROJECT failed at $DEPLOQ_STEP\"}"
```

`$VAR` and `${VAR}` are replaced by environment variables when the config is loaded, so secrets stay out of the file. Write `$$` for a plain `$`. `DEPLOQ_PROJECT`, `DEPLOQ_SHA`, `DEPLOQ_STEP` and `DEPLOQ_ERROR` are left for your commands, which get them from deploq.

Use `deploy_command` to run your own script in place of `docker compose build` and `up -d`. All settings: [Configuration](docs/pages/configuration.md).

Set `DEPLOQ_GITHUB_TOKEN` when using `require_status_checks`.

## API

| Endpoint | Method | Description |
|----------|--------|-------------|
| `/webhook/{project}` | POST | Receive webhook, trigger deploy |
| `/status/{project}` | GET | Last deploy result (SHA, step, timestamp, error) |
| `/health` | GET | Health check (`{"status":"ok"}`) |

## Deploy Pipeline

```
webhook received
  → verify signature (HMAC-SHA256 for GitHub, token for generic)
  → check event type filter (push/release/ping)
  → check branch filter (skipped for release events)
  → check duplicate SHA
  → a deploy is running: answer 202 "coalesced", then deploy the newest commit if it is another one
  → wait for CI status checks (if enabled)
  → git fetch origin <branch>
  → git reset --hard origin/<branch> (with CI status checks: the checked commit)
  → docker compose build
  → docker compose up -d (or your deploy_command in place of both)
  → on failure: run on_failure hook (if configured)
```

## Webhook Setup

### GitHub

1. Go to repo **Settings → Webhooks → Add webhook**
2. Payload URL: `https://deploy.example.com/webhook/my-app`
3. Content type: `application/json`
4. Secret: same as `DEPLOQ_SECRET_MY_APP`
5. Events: Select `push` and/or `Releases` (matching your `trigger` config)

### Generic CI (GitHub Actions, GitLab, etc.)

```yaml
- run: |
    curl -X POST https://deploy.example.com/webhook/my-app \
      -H "X-Deploq-Token: ${{ secrets.DEPLOQ_TOKEN }}" \
      -H "Content-Type: application/json" \
      -d '{"ref":"${{ github.ref }}","sha":"${{ github.sha }}"}'
```

## CLI Commands

```
deploq serve              # Start webhook server
deploq deploy <project>   # Manual deploy
deploq init               # Generate deploq.yaml
deploq validate           # Validate config
deploq version            # Print version
```

## Production Setup

<details>
<summary><strong>systemd</strong></summary>

```bash
sudo mkdir -p /etc/deploq

sudo tee /etc/deploq/deploq.yaml << 'EOF'
listen: ":9090"
projects:
  my-app:
    path: /home/deploy/my-app
    branch: main
    secret: "${DEPLOQ_SECRET_MY_APP}"
EOF

echo "DEPLOQ_SECRET_MY_APP=$(openssl rand -hex 20)" | sudo tee /etc/deploq/env
sudo chmod 600 /etc/deploq/env

sudo useradd --system --create-home --groups docker deploy
sudo mkdir -p /opt/deploq
sudo curl -fsSL https://raw.githubusercontent.com/us/deploq/main/scripts/deploq.service \
  -o /etc/systemd/system/deploq.service
sudo systemctl daemon-reload
sudo systemctl enable --now deploq
```

</details>

<details>
<summary><strong>Caddy reverse proxy</strong></summary>

```
deploy.example.com {
    reverse_proxy localhost:9090
}
```

</details>

## Documentation

Full documentation available at [docs/](docs/).

## Contributing

PRs welcome. Please run `gofmt`, `go vet`, and `go test ./...` before submitting.

## License

MIT
