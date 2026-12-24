# Shipwatch

A read-only dashboard that shows what is running in production, whether it is behind `main`, and what is blocking the next release.

> **Running at [shipwatch.nexlabs.cloud](https://shipwatch.nexlabs.cloud).** The visual design and the history page are still open: see the [implementation plan](docs/plan.md).

## Why

A release can pass staging and still never reach production, and nothing says so. GitHub shows runs, Grafana shows servers, and an uptime monitor shows whether a site answers. None of them compares the commit on `main` with the commit in production.

## What it shows

- The version in production for each application, compared with `main`
- Running and failed pipelines, down to the failed job and step
- Open pull requests: ready, failing, behind, or in conflict
- Open Dependabot alerts
- Staging environments that are running, and for how long
- Which `platform-workflows` version each repository uses
- Pipeline duration and failure rate over 90 days (planned with the visual design)

Important events are also sent to Telegram.

Visitors see public repositories only. Private repositories and security details require a login.

## Stack

Go, htmx, and SQLite, shipped as one container.

## Documents

Start with the [product overview](PRODUCT.md), then the [documentation index](docs/README.md).
