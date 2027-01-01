# Introduction

deploq is a lightweight, single-binary webhook deploy tool for Docker Compose projects.

It receives GitHub webhooks (or generic HTTP calls from CI), pulls the latest code, and runs `docker compose build && docker compose up -d`.

## Features

- **One binary**: needs only git, a shell and docker on the server
- **GitHub & Generic webhooks** — HMAC-SHA256 or token-based verification
- **Event filtering** — trigger on push, release, or both
- **CI status checks** — wait for GitHub CI to pass before deploying
- **Failure hooks** — run shell commands on deploy failure (Slack, email, etc.)
- **Deploy status** — REST API to check last deploy result
- **Concurrent safety** — per-project locking, duplicate SHA detection
- **Graceful shutdown**: waits up to 5 minutes for a running deploy, [not under systemd](production.md)

## How It Works

```
webhook received
  → verify signature
  → check event type filter
  → check branch filter
  → wait for a running deploy of the project
  → wait for CI (if enabled)
  → git fetch + reset
  → docker compose build
  → docker compose up -d (or your deploy_command in place of both)
```
