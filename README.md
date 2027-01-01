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

### [0.1.3](https://github.com/us/deploq/compare/v0.1.2...v0.1.3) (2027-01-01)


#### Features

* **deploy:** let a deploy that ran out of time clean up ([09ced62](https://github.com/us/deploq/commit/09ced62178bb82622fba2b689dc679a8cb57a95e))


#### Bug Fixes

* **deploy:** keep a deploy that ends right at its limit a success ([3d31759](https://github.com/us/deploq/commit/3d31759793a4738826201be359b6fa09e44bbcef))
* **server:** start no new deploy after the stop signal ([3930f52](https://github.com/us/deploq/commit/3930f52956eac8b4b43a65581ad4beb9e63b55e0))

[Full changelog](CHANGELOG.md)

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
- **Deploy status API** — `/status/{project}` returns the last deploy result and the running and waiting deploy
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

`$VAR` and `${VAR}` are replaced by environment variables when the config is loaded, so secrets stay out of the file. Write `$$` for a plain `$`. `DEPLOQ_PROJECT`, `DEPLOQ_SHA`, `DEPLOQ_STEP`, `DEPLOQ_ERROR` and `DEPLOQ_OUTPUT` are left for your commands, which get them from deploq.

Use `deploy_command` to run your own script in place of `docker compose build` and `up -d`. All settings: [Configuration](docs/pages/configuration.md).

Set `DEPLOQ_GITHUB_TOKEN` when using `require_status_checks`.

## API

| Endpoint | Method | Description |
|----------|--------|-------------|
| `/webhook/{project}` | POST | Receive webhook, trigger deploy |
| `/status/{project}` | GET | Last deploy result (SHA, step, timestamp, error), running and waiting deploy |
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
