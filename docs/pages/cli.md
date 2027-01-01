# CLI Commands

```
deploq serve              # Start webhook server
deploq deploy <project>   # Manual deploy (synchronous)
deploq init               # Generate deploq.yaml template
deploq validate           # Validate config
deploq version            # Print version
```

`serve`, `deploy` and `validate` read `./deploq.yaml`. Another file goes before the project name: `deploq deploy -config /etc/deploq/deploq.yaml my-app`.

`deploq deploy` runs on its own: it does not wait for CI status checks, has no `deploy_timeout`, does not run `on_failure`, does not show up in `/status`, and does not know whether the server is deploying the same project or another one in the same git clone. Do not run both at once.

Ctrl+C ends the deploy and the commands it runs. They have 30 seconds to clean up. What was already deployed stays. A second Ctrl+C does not wait and can leave them running.

The commands have no terminal: they cannot ask for a password or write to `/dev/tty`, and a `sudo` that needs a password fails. Git must be able to fetch without a question.
