# CI Status Checks

Wait for GitHub CI to pass before deploying.

## Setup

1. Set the GitHub token:
```bash
export DEPLOQ_GITHUB_TOKEN="ghp_your_token_here"
```

2. Enable in config:
```yaml
projects:
  my-app:
    require_status_checks: true
    required_check_names: [build, test]  # required
    status_check_max_wait: 10m           # default: 5m
    checks_discovery_timeout: 3m         # default: 2m
```

## How It Works

`required_check_names` are the names of the check runs as GitHub shows them on the commit. For GitHub Actions that is the job name. Only these checks count; any other check is ignored.

Give each of these jobs a name that no other job has, also not in another workflow. Of several checks with the same name only the one that started last counts, so a green one can hide a red one.

When a webhook arrives, deploq polls the GitHub check runs API:

```
GET /repos/{owner}/{repo}/commits/{sha}/check-runs
```

- **every named check succeeded**: deploy exactly this commit, even if the branch has moved on
- **still running**: ask again after 10s, 20s, then every 30s
- **one ended in any other way** (failed, cancelled, skipped): no deploy
- **one never appeared within `checks_discovery_timeout`**: no deploy
- **not finished within `status_check_max_wait`**: no deploy
- **GitHub is down, unreachable or limits the requests**: keep asking until `status_check_max_wait`, then no deploy
- **GitHub refuses the question three times in a row** (wrong token, unknown repository): no deploy

## Requirements

- `DEPLOQ_GITHUB_TOKEN` must be set when `require_status_checks: true`; for a private repository it needs read access to checks
- `checks_discovery_timeout` must be less than `status_check_max_wait`
- `status_check_max_wait` must be less than `deploy_timeout`
- Release events have no SHA — CI check is skipped with a warning
