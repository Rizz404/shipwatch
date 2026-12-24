# Shipwatch

A read-only dashboard that shows what is running in production, whether it is behind `main`, and what is blocking the next release.

> **Running at [shipwatch.nexlabs.cloud](https://shipwatch.nexlabs.cloud).** See the [implementation plan](docs/plan.md) for what is left.

![Overview page: every application with its route from main to production](docs/images/overview.png)

## Why

A release can pass staging and still never reach production, and nothing says so. GitHub shows runs, Grafana shows servers, and an uptime monitor shows whether a site answers. None of them compares the commit on `main` with the commit in production.

## What it shows

- The version in production for each application, compared with `main`
- Running and failed pipelines, down to the failed job and step
- Open pull requests: ready, failing, behind, or in conflict
- Open Dependabot alerts
- Staging environments that are running, and for how long
- Which `platform-workflows` version each repository uses
- Pipeline duration and failure rate over 90 days

Important events are also sent to Telegram, where `/status`, `/prs`, and `/alerts` answer the owner.

Visitors see public repositories only. Private repositories and security details require a login.

<img src="docs/images/overview-phone.png" alt="The overview on a phone in dark mode" width="320">

## Stack

Go, htmx, and SQLite, shipped as one container.

## Run it

```sh
go test ./...
SHIPWATCH_GITHUB_TOKEN=... go run . serve
```

It listens on `127.0.0.1:8080`. All settings are in [operations](docs/operations.md#configuration). The Overpass fonts are under the [SIL Open Font License](internal/web/static/fonts/OFL-overpass.txt).

## Documents

Start with the [product overview](PRODUCT.md), then the [documentation index](docs/README.md).
