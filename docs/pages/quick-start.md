# Quick Start

## 1. Generate Config

```bash
deploq init
```

This creates a `deploq.yaml` template and prints the line for the next step.

## 2. Set Environment Variables

```bash
export DEPLOQ_SECRET_MY_APP="$(openssl rand -hex 20)"
```

The name comes from your folder: use the one that `deploq init` printed.

## 3. Validate Config

```bash
deploq validate
```

## 4. Start Server

```bash
deploq serve
```

The server listens on the configured address (default `:9090`) and accepts webhooks at `/webhook/{project}`.

## 5. Configure Webhook

Add a webhook in your GitHub repository settings pointing to `https://your-server/webhook/your-project`.
