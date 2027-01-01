# Failure Hooks

Run shell commands when a deploy fails.

## Configuration

```yaml
projects:
  my-app:
    on_failure: |
      curl -s -X POST "${SLACK_WEBHOOK}" -H 'Content-Type: application/json' \
        -d "{\"text\":\"Deploy of $DEPLOQ_PROJECT failed at $DEPLOQ_STEP\"}"
```

The double quotes around the message matter: inside single quotes the shell does not fill in the variables. For anything longer, call a script: `on_failure: /opt/deploq/notify.sh`.

## Say Why It Failed

`DEPLOQ_OUTPUT` holds the last lines that the failed command printed. They contain line breaks and quotes, so let `jq` build the JSON:

```sh
#!/bin/sh
# /opt/deploq/notify.sh
jq -n --arg text "Deploy of $DEPLOQ_PROJECT failed at $DEPLOQ_STEP: $DEPLOQ_ERROR
$DEPLOQ_OUTPUT" '{text: $text}' |
  curl -s -X POST "$SLACK_WEBHOOK" -H 'Content-Type: application/json' -d @-
```

Output can hold secrets. deploq replaces the ones it knows with `[REDACTED]`: the webhook secrets, passwords in URLs, and the values of its own environment variables whose name contains `SECRET`, `TOKEN`, `PASSWORD`, `PASSWD`, `CREDENTIAL` or `WEBHOOK` or ends in `_KEY` or `_DSN`. Values shorter than 6 characters stay. It cannot know a secret that your script reads from elsewhere, so send the output only where you would send the log.

## Environment Variables

The hook receives these env vars:

| Variable | Description |
|----------|-------------|
| `DEPLOQ_PROJECT` | Project name |
| `DEPLOQ_SHA` | Commit SHA. The requested one if the project folder was not updated yet, empty if the request named none, as a release does |
| `DEPLOQ_STEP` | Failed step: `status_check`, `git_fetch`, `git_reset`, `git_sha`, `compose_build`, `compose_up`, `deploy_command` or `panic` |
| `DEPLOQ_ERROR` | Error message (sanitized, max 512 chars) |
| `DEPLOQ_OUTPUT` | Last lines of the failed command, at most 2000 bytes, after a line `[...]` if something was cut. Empty if there is no output, as for `status_check` |

## Behavior

- Runs via `sh -c` with a 30-second timeout, and is killed 30 seconds later if it ignores SIGTERM
- Runs for deploys started by a webhook, not for `deploq deploy`
- Hook failures are logged but don't affect deploy status
- Error messages are sanitized: newlines replaced with spaces, null bytes removed, truncated to 512 chars (UTF-8 safe)
