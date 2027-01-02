# Event Filtering

Control which webhook events trigger deploys with the `trigger` config.

## Supported Events

- `push` — triggered on git push to the configured branch
- `release` — triggered when a GitHub release is published; its other actions (`created`, `edited` and so on) get `200` with `"status":"skipped"`

## Configuration

```yaml
projects:
  my-app:
    trigger: [push]          # default: only push events
    # trigger: [release]     # only release events
    # trigger: [push, release]  # both
```

## Ping Events

GitHub sends a `ping` event when a webhook is first created. deploq answers `200 {"status":"pong"}`, or 400 if the webhook's content type is not `application/json`.

## Branch Filtering

Push events are filtered by the configured `branch`. Release events skip branch filtering since they are tag-based.
