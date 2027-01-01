# CLI Commands

```
deploq serve              # Start webhook server
deploq deploy <project>   # Manual deploy (synchronous)
deploq init               # Generate deploq.yaml template
deploq validate           # Validate config
deploq version            # Print version
```

`serve`, `deploy` and `validate` read `./deploq.yaml`. Another file goes before the project name: `deploq deploy -config /etc/deploq/deploq.yaml my-app`.

`deploq deploy` runs on its own: it does not wait for CI status checks, has no `deploy_timeout`, does not run `on_failure`, does not show up in `/status`, and does not know whether the server is deploying the same project. Do not run both at once.
