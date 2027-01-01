# API Endpoints

| Endpoint | Method | Description |
|----------|--------|-------------|
| `/webhook/{project}` | POST | Receive webhook, trigger deploy |
| `/status/{project}` | GET | Last deploy result |
| `/health` | GET | Health check |

## POST /webhook/{project}

Trigger a deploy for the named project.

### Response Codes

| Status | Body | Meaning |
|--------|------|---------|
| 202 | `{"status":"accepted","sha":"..."}` | Deploy started |
| 202 | `{"status":"coalesced","reason":"..."}` | A deploy is running; when it ends, the newest commit is deployed if it is another one |
| 200 | `{"status":"skipped","reason":"..."}` | Skipped (branch mismatch, event type, commit already deployed) |
| 200 | `{"status":"pong"}` | Ping event |
| 401 | `unauthorized` | Signature/token invalid |
| 404 | `project not found` | Unknown project |
| 400 | `invalid project name` | Bad project name |
| 400 | `invalid payload` | Not JSON, or an event or action that deploq does not handle |

## GET /status/{project}

Returns the last finished deploy since deploq started. It needs no login, so do not expose it to the internet if project names or errors are private.

```json
{
  "sha": "abc1234...",
  "step": "done",
  "timestamp": "2026-03-15T14:30:00Z"
}
```

A failed deploy has the failed `step` and an `error`. Before the first deploy the answer is `{"status":"no deploys yet"}`.

## GET /health

```json
{"status": "ok"}
```
