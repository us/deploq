# API Endpoints

| Endpoint | Method | Description |
|----------|--------|-------------|
| `/webhook/{project}` | POST | Receive webhook, trigger deploy |
| `/status/{project}` | GET | Last finished deploy, and the running and waiting one |
| `/health` | GET | Health check |

## POST /webhook/{project}

Trigger a deploy for the named project.

### Response Codes

| Status | Body | Meaning |
|--------|------|---------|
| 202 | `{"status":"accepted","sha":"..."}` | Deploy started |
| 202 | `{"status":"coalesced","reason":"..."}` | A deploy is running; when it ends, the newest commit is deployed if it is another one. The same commit is not tried again, even if its checks, build or deploy command fail |
| 200 | `{"status":"skipped","reason":"..."}` | Skipped (branch mismatch, event type, release action other than `published`, commit already deployed) |
| 200 | `{"status":"pong"}` | Ping event |
| 503 | `deploq is stopping, ...` | deploq was told to stop; send the webhook again after the restart |
| 401 | `unauthorized` | Signature/token invalid |
| 404 | `project not found` | Unknown project |
| 400 | `invalid project name` | Bad project name |
| 503 | `too many big requests at once, ...` | Other requests over 1 MB are being read; send the webhook again |
| 413 | `request body too large` | More than 25 MB, which GitHub never sends |
| 400 | `invalid payload` | Not JSON, a missing or invalid field, or an event that deploq does not handle |

## GET /status/{project}

Returns the last finished deploy since deploq started. It needs no login, so do not expose it to the internet if project names, errors, or the time and commit of your deploys are private.

```json
{
  "sha": "abc1234...",
  "step": "done",
  "timestamp": "2026-03-15T14:30:00Z"
}
```

A failed deploy has the failed `step` and an `error`. Before the first deploy has finished, the answer has `"status":"no deploys yet"` instead of these fields.

Two more fields are there only while a deploy runs or waits:

```json
{
  "status": "no deploys yet",
  "running": {
    "commit": "abc1234...",
    "phase": "deploy_command",
    "since": "2026-03-15T14:30:00Z"
  },
  "waiting": {
    "commit": "def5678..."
  }
}
```

- `running.commit` is empty if the request named no commit, as a release does, until the project folder is updated.
- `running.phase` is one of the [steps](failure-hooks.md#environment-variables), `starting` at the very beginning, or `on_failure` while the hook runs.
- `waiting` starts when the running deploy ends. An empty `commit` means the newest commit of the branch.

## GET /health

```json
{"status": "ok"}
```
