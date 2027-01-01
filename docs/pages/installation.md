# Installation

## Binary Download

Download the latest release for your platform:

```bash
# Linux amd64
curl -L https://github.com/us/deploq/releases/latest/download/deploq-linux-amd64 -o deploq
chmod +x deploq
sudo mv deploq /usr/local/bin/

# Other platforms:
# deploq-linux-arm64
# deploq-darwin-amd64
# deploq-darwin-arm64
```

## Go Install

```bash
go install github.com/us/deploq/cmd/deploq@latest
```

## Build from Source

```bash
git clone https://github.com/us/deploq.git
cd deploq
make build
```

## Upgrading from v0.0.3

- `require_status_checks: true` now needs `required_check_names`, the names of the GitHub check runs to wait for. Without them deploq does not start. See [CI Status Checks](ci-status-checks.md).
- Only check runs count, such as GitHub Actions jobs. Commit statuses of older CI tools no longer do.
- With a `status_check_max_wait` of 2 minutes or less, also set a shorter `checks_discovery_timeout` (default 2m).
- A webhook that arrives during a deploy is answered with 202 `coalesced`, no longer 409, and if it names another commit, that one is deployed afterwards.

Run `deploq validate` with the new binary before you restart the service.
