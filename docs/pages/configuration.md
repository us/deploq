# Configuration

deploq uses a YAML configuration file with environment variable interpolation.

## Full Example

```yaml
listen: ":9090"

projects:
  backend:
    path: /home/deploy/backend
    branch: main
    secret: "${DEPLOQ_SECRET_BACKEND}"
    compose_file: docker-compose.prod.yml
    deploy_timeout: 15m
    trigger: [push]
    require_status_checks: true
    required_check_names: [build, test]
    status_check_max_wait: 10m
    on_failure: |
      curl -s -X POST "${SLACK_WEBHOOK}" -H 'Content-Type: application/json' \
        -d "{\"text\":\"Deploy of $DEPLOQ_PROJECT failed at $DEPLOQ_STEP\"}"

  frontend:
    path: /home/deploy/frontend
    branch: main
    secret: "${DEPLOQ_SECRET_FRONTEND}"
    deploy_command: ./scripts/deploy.sh
```

## Fields

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `path` | string | required | Project directory, a git clone. Use an absolute path |
| `branch` | string | required | Branch to deploy |
| `secret` | string | required | Webhook secret (min 16 chars) |
| `compose_file` | string | `docker-compose.yml` | Docker Compose file name |
| `deploy_command` | string | empty | Shell command that replaces `docker compose build` and `up -d` |
| `deploy_timeout` | duration | `15m` | Maximum deploy duration |
| `trigger` | string[] | `[push]` | Event types to trigger deploy |
| `on_failure` | string | empty | Shell command to run on failure |
| `require_status_checks` | bool | `false` | Wait for CI before deploying |
| `required_check_names` | string[] | empty | Check runs that must succeed. Required with `require_status_checks` |
| `status_check_max_wait` | duration | `5m` | Max wait for CI, part of `deploy_timeout` |
| `checks_discovery_timeout` | duration | `2m` | Max wait for the named checks to appear |

## Environment Variables

`$VAR` and `${VAR}` are replaced by environment variables in the whole file, comments included, when the config is loaded. A variable that is not set stops the start. Write `$$` for a plain `$`.

`DEPLOQ_PROJECT`, `DEPLOQ_SHA`, `DEPLOQ_STEP`, `DEPLOQ_ERROR` and `DEPLOQ_OUTPUT` are the exception in `on_failure` and `deploy_command`: unless you set them yourself, they stay as written there, because deploq gives them to your commands. Inside single quotes the shell does not fill them in, so use double quotes.

An unknown key is ignored with a warning in the log.

## Deploy Command

`deploy_command` runs with `sh -c` in the project directory after the git update, with `DEPLOQ_PROJECT` and `DEPLOQ_SHA` set. An exit code other than 0 is a failed deploy. deploq logs the command, so write a secret in it as `$$TOKEN`: the shell then reads the variable, and the log shows only its name.

At `deploy_timeout` the command and everything it started get SIGTERM. They have 30 seconds to clean up, then whatever still runs is killed. So a script can put things back:

```sh
#!/bin/sh
# deploy.sh
trap 'docker start my-app-old; exit 1' TERM
```

The shell runs the trap when the command it waits for has ended, which also got the signal. Docker itself goes on with what it was asked to do: a container that is just being replaced can still look healthy and stop a moment later, so do not remove its stand-in in the cleanup. The error then starts with `deploy_timeout reached`.

Wait until the containers are healthy before the deploy counts as done:

```yaml
projects:
  my-app:
    deploy_command: docker compose build && docker compose up -d --wait
```

`--wait` also fails when a service that is meant to run once has ended, unless another service depends on it with `service_completed_successfully`.

## Going Back

`git revert` the bad commit and push. Server and branch stay equal, and the next push does not bring the bad version back.
