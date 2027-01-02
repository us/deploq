# Deploy Pipeline

## Steps

```
1. Webhook received
2. Verify signature (HMAC-SHA256 for GitHub, token for generic)
3. Check event type filter (push/release/ping)
4. Check branch filter (skipped for release events)
5. Check duplicate SHA
6. A deploy is running: answer 202 "coalesced", then deploy the newest commit if it is another one
7. Wait for CI status checks (if enabled)
8. git fetch origin <branch>
9. git reset --hard origin/<branch> (with CI status checks: the checked commit)
10. docker compose build
11. docker compose up -d (or your deploy_command in place of 10 and 11)
12. On failure: run on_failure hook (if configured)
```

## Locking

Only one deploy per project runs at a time. Webhooks that arrive meanwhile get 202 with `"status":"coalesced"`. When the deploy ends, they cause at most one more: of the last pushed commit, if it is not the one just deployed. A release event that arrives meanwhile causes one more deploy only where `trigger` has no `push`. Different projects deploy side by side.

Projects can share one git clone: they take turns for steps 8 and 9. They do not wait for each other's build, so the other project can change the files during it, also to another `branch` or to a commit whose checks nobody waited for. Give each project its own clone if their `branch` or CI settings differ.

## Submodules

By default git does not update submodules in steps 8 and 9. If your project has some, do it in `deploy_command`. It does not read `compose_file`: name another file with `docker compose -f`.

```yaml
deploy_command: git submodule update --init --recursive && docker compose build && docker compose up -d
```

## Duplicate Detection

A webhook for the commit that was deployed last, successfully, gets 200 with `"status":"skipped"`. A commit whose deploy failed can be sent again, but only after that deploy has ended: sent while the same commit is being deployed, it is answered with 202 `coalesced` and starts no second try, even if the checks, the build or the deploy command then fail.
