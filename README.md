# Shipwatch

A read-only dashboard that shows what is running in production, whether it is behind `main`, and what is blocking the next release.

> **Status: planning.** This repository contains documents only. Nothing described here is built yet.

## Why

A release can pass staging and still never reach production, and nothing says so. GitHub shows runs, Grafana shows servers, and an uptime monitor shows whether a site answers. None of them compares the commit on `main` with the commit in production.

## What it will show

- The version in production for each application, compared with `main`
- Running and failed pipelines, down to the failed job and step
- Open pull requests: ready, failing, behind, or in conflict
- Open Dependabot alerts
- Staging environments that are running, and for how long
- Which `platform-workflows` version each repository uses
- Pipeline duration and failure rate over 90 days

Important events are also sent to Telegram.

Visitors see public repositories only. Private repositories and security details require a login.

## Planned stack

Go, htmx, and SQLite, shipped as one container.

## Documents

Start with the [product overview](PRODUCT.md), then the [documentation index](docs/README.md).
